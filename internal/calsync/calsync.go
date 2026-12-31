// Package calsync keeps a calendar on this computer in step with a calendar a server holds (Hearth, or any CalDAV server), both ways.
//
// The rules, in the order they matter:
//   - Nothing is lost. An event removed on the server is archived here, never purged. An event changed here and removed there is kept and
//     put back on the server. When both sides changed the same event, both copies stay: the server's takes the event's place and the copy of
//     this computer's change is kept beside it, named "(your change)".
//   - Offline is normal. A failed call leaves the event marked changed and the next run tries again; nothing waits on the network to be saved here.
//   - A server's delete never reaches an event that has an unsent change.
package calsync

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/dav"
	"github.com/patrickryan01/halyard/internal/localcal"
	"github.com/patrickryan01/halyard/internal/store"
)

// Remote is the part of a CalDAV client the sync uses.
type Remote interface {
	Collections(ctx context.Context, kind string) ([]dav.Collection, error)
	Events(ctx context.Context, cal string, from, to time.Time) ([]dav.Object, error)
	Put(ctx context.Context, ref, contentType, data, etag string) (string, error)
	Delete(ctx context.Context, ref, etag string) error
}

// Store is the part of the local store the sync uses.
type Store interface {
	Calendars() ([]store.Calendar, error)
	PutCalendar(store.Calendar) error
	CalendarEvents(withRemoved bool, calendars ...string) ([]localcal.Event, error)
	PutCalendarEvents(...localcal.Event) error
}

// Result says what a run did.
type Result struct {
	Pulled, Pushed, Archived, Conflicts, Failed int
	Errors                                      []string
}

// Window is how far around today events are kept in step.
var (
	Back  = 365 * 24 * time.Hour
	Ahead = 2 * 365 * 24 * time.Hour
)

// CalendarID names the local mirror of a remote calendar.
func CalendarID(source, prefix, remoteURL string) string {
	return source + ":" + prefix + remoteURL
}

// Run syncs every calendar the remote lists. source is "hearth" or "dav"; prefix keeps two accounts' calendars apart.
func Run(ctx context.Context, st Store, r Remote, source, prefix string, now time.Time) (Result, error) {
	var res Result
	cols, err := r.Collections(ctx, "calendar")
	if err != nil {
		return res, err
	}
	have, err := st.Calendars()
	if err != nil {
		return res, err
	}
	for _, col := range cols {
		id := CalendarID(source, prefix, col.URL)
		cal := store.Calendar{ID: id, Name: col.Name, Color: col.Color, Source: source, Remote: col.URL}
		for _, h := range have {
			if h.ID == id {
				cal = h
				cal.Name = col.Name
			}
		}
		if cal.Color == "" {
			cal.Color = "#4f8df7"
		}
		if err := st.PutCalendar(cal); err != nil {
			return res, err
		}
		if err := syncOne(ctx, st, r, cal, now, &res); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", col.Name, err))
		}
	}
	if res.Failed == len(cols) && len(cols) > 0 {
		return res, errors.New(strings.Join(res.Errors, "; "))
	}
	return res, nil
}

func syncOne(ctx context.Context, st Store, r Remote, cal store.Calendar, now time.Time, res *Result) error {
	objs, err := r.Events(ctx, cal.Remote, now.Add(-Back), now.Add(Ahead))
	if err != nil {
		return err
	}
	local, err := st.CalendarEvents(true, cal.ID)
	if err != nil {
		return err
	}
	byHref, byID := map[string]*localcal.Event{}, map[string]*localcal.Event{}
	for i := range local {
		if local[i].RemoteHref != "" {
			byHref[local[i].RemoteHref] = &local[i]
		}
		byID[local[i].ID] = &local[i]
	}
	seen := map[string]bool{}
	var save []localcal.Event
	for _, o := range objs {
		evs, err := localcal.ParseICS(o.Data, cal.ID, time.UTC, now)
		if err != nil || len(evs) == 0 {
			continue
		}
		// one object holds one event (with its changed repeats folded in); a server that packs several is read for the first
		in := evs[0]
		seen[o.URL] = true
		mine := byHref[o.URL]
		if mine == nil {
			mine = byID[in.ID]
		}
		in.Calendar, in.RemoteHref, in.RemoteETag, in.Dirty = cal.ID, o.URL, o.ETag, false
		switch {
		case mine == nil:
			save = append(save, in)
			res.Pulled++
		case mine.RemoteETag == o.ETag && !mine.Dirty:
			// nothing changed on either side
		case !mine.Dirty:
			in.ID, in.Reminders = mine.ID, mine.Reminders
			save = append(save, in)
			res.Pulled++
		case mine.RemoteETag == o.ETag:
			// only this computer changed it: it is pushed below
		default:
			// both changed it: the server's copy takes the event's place and this computer's change is kept beside it
			keep := *mine
			keep.ID = localcal.NewID()
			keep.Title += " (your change)"
			keep.RemoteHref, keep.RemoteETag, keep.Dirty = "", "", true
			in.ID, in.Reminders = mine.ID, mine.Reminders
			save = append(save, in, keep)
			res.Conflicts++
		}
	}
	// events this computer holds that the server no longer lists, inside the window
	for i := range local {
		e := &local[i]
		if e.RemoteHref == "" || seen[e.RemoteHref] || e.Removed != nil && !e.Dirty {
			continue
		}
		if !inWindow(e, now) {
			continue
		}
		switch {
		case e.Dirty && e.Removed != nil:
			// removed here and already gone there
			e.Dirty, e.RemoteHref, e.RemoteETag = false, "", ""
			save = append(save, *e)
		case e.Dirty:
			// changed here, removed there: the change wins and the event goes back to the server
			e.RemoteHref, e.RemoteETag = "", ""
			save = append(save, *e)
		default:
			// removed there (Hearth archives): it is archived here too, so it can still be put back
			t := now
			e.Removed, e.RemoteHref, e.RemoteETag = &t, "", ""
			save = append(save, *e)
			res.Archived++
		}
	}
	if len(save) > 0 {
		if err := st.PutCalendarEvents(save...); err != nil {
			return err
		}
	}
	return push(ctx, st, r, cal, res)
}

func inWindow(e *localcal.Event, now time.Time) bool {
	if e.Rule != "" {
		return true
	}
	return e.End.After(now.Add(-Back)) && e.Start.Before(now.Add(Ahead))
}

// push sends every event with a change that has not reached the server.
func push(ctx context.Context, st Store, r Remote, cal store.Calendar, res *Result) error {
	local, err := st.CalendarEvents(true, cal.ID)
	if err != nil {
		return err
	}
	for _, e := range local {
		if !e.Dirty {
			continue
		}
		switch {
		case e.Removed != nil:
			if e.RemoteHref != "" {
				if err := r.Delete(ctx, e.RemoteHref, e.RemoteETag); err != nil {
					res.Failed++
					res.Errors = append(res.Errors, e.Title+": "+err.Error())
					continue
				}
			}
			e.Dirty, e.RemoteHref, e.RemoteETag = false, "", ""
		default:
			ref, etag := e.RemoteHref, e.RemoteETag
			if ref == "" {
				ref, etag = dav.ObjectURL(cal.Remote, safeName(e.ID), ".ics"), ""
			}
			tag, err := r.Put(ctx, ref, "text/calendar; charset=utf-8", localcal.ICS("", []localcal.Event{e}), etag)
			if err != nil {
				res.Failed++
				res.Errors = append(res.Errors, e.Title+": "+err.Error())
				continue
			}
			e.Dirty, e.RemoteHref, e.RemoteETag = false, ref, tag
			res.Pushed++
		}
		if err := st.PutCalendarEvents(e); err != nil {
			return err
		}
	}
	return nil
}

// safeName makes an event id fit in an address: Hearth's own object names are its ids too.
func safeName(id string) string {
	return strings.ReplaceAll(url.PathEscape(id), "%", "_")
}
