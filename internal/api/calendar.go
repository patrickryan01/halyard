package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/localcal"
	"github.com/patrickryan01/halyard/internal/store"
)

// The calendar on this computer: calendars, events with repeats, import and export. It works with no server of any kind; a server's
// calendar (Hearth, CalDAV) is another source that fills the same lists.

const defaultCalendarID = "mine"

var calendarColors = []string{"#4f8df7", "#e8710a", "#188038", "#a142f4", "#d93025", "#12b5cb", "#f538a0", "#7cb342"}

func (s *Server) calendars() ([]store.Calendar, error) {
	cs, err := s.Eng.St.Calendars()
	if err != nil {
		return nil, err
	}
	if len(cs) == 0 {
		// first run: one calendar of the person's own, so the calendar opens ready to use
		c := store.Calendar{ID: defaultCalendarID, Name: "My calendar", Color: calendarColors[0], Source: "local"}
		if err := s.Eng.St.PutCalendar(c); err != nil {
			return nil, err
		}
		cs = []store.Calendar{c}
	}
	return cs, nil
}

func (s *Server) zone(name string) *time.Location {
	if l, err := time.LoadLocation(name); err == nil && name != "" {
		return l
	}
	return time.Local
}

// eventIn is what the window sends for an event: instants in RFC 3339, or dates for an all-day event.
type eventIn struct {
	Key      string `json:"key"` // the occurrence being changed; empty for a new event
	ID       string `json:"id"`
	Scope    string `json:"scope"`
	Calendar string `json:"calendar"`
	Title    string `json:"title"`
	Notes    string `json:"notes"`
	Place    string `json:"place"`
	Start    string `json:"start"`
	End      string `json:"end"`
	AllDay   bool   `json:"allDay"`
	TZ       string `json:"tz"`
	Repeat   struct {
		Freq      string   `json:"freq"`
		Interval  int      `json:"interval"`
		Days      []string `json:"days"`
		MonthMode string   `json:"monthMode"`
		End       string   `json:"end"`
		Until     string   `json:"until"`
		Count     int      `json:"count"`
	} `json:"repeat"`
	Guests []localcal.Attendee `json:"guests"`
}

func parseWhen(v string, allDay bool, loc *time.Location) (time.Time, error) {
	v = strings.TrimSpace(v)
	if allDay {
		if len(v) > 10 {
			v = v[:10]
		}
		return time.ParseInLocation("2006-01-02", v, time.UTC)
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	return time.ParseInLocation("2006-01-02T15:04", v, loc)
}

func (in eventIn) rule(start time.Time, loc *time.Location) (string, error) {
	f := localcal.RuleForm{Freq: in.Repeat.Freq, Interval: in.Repeat.Interval, Days: in.Repeat.Days, MonthMode: in.Repeat.MonthMode,
		End: in.Repeat.End, Count: in.Repeat.Count, Start: start.In(loc)}
	if in.Repeat.Until != "" {
		u, err := time.ParseInLocation("2006-01-02", in.Repeat.Until[:min(10, len(in.Repeat.Until))], loc)
		if err != nil {
			return "", errors.New("the last day of the repeat is not a date")
		}
		f.Until = u.Add(24*time.Hour - time.Second)
	}
	return localcal.BuildRule(f)
}

func (s *Server) calendarRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/cal/state", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		cs, err := s.calendars()
		if err != nil {
			return nil, err
		}
		return map[string]any{"calendars": cs, "hearth": s.hearthConnected()}, nil
	}))
	h("POST /api/cal/calendar/save", call(s, func(ctx context.Context, in store.Calendar) (any, error) {
		in.Name = strings.TrimSpace(in.Name)
		if in.Name == "" {
			return nil, errors.New("Give the calendar a name.")
		}
		cs, err := s.calendars()
		if err != nil {
			return nil, err
		}
		if in.ID == "" {
			in.ID = localcal.NewID()
			in.Source = "local"
			if in.Color == "" {
				in.Color = calendarColors[len(cs)%len(calendarColors)]
			}
		} else {
			old, ok := findCal(cs, in.ID)
			if !ok {
				return nil, errors.New("That calendar is not here.")
			}
			// the source and where it lives are not the window's to change
			in.Source, in.Remote, in.Sync, in.Gone = old.Source, old.Remote, old.Sync, false
		}
		return in, s.Eng.St.PutCalendar(in)
	}))
	// A calendar is taken off the list, never emptied: its events stay, archived, and the calendar can be brought back from the file.
	h("POST /api/cal/calendar/remove", call(s, func(ctx context.Context, in struct{ ID string }) (any, error) {
		cs, err := s.calendars()
		if err != nil {
			return nil, err
		}
		c, ok := findCal(cs, in.ID)
		if !ok {
			return nil, errors.New("That calendar is not here.")
		}
		if len(cs) == 1 {
			return nil, errors.New("Keep at least one calendar.")
		}
		c.Gone = true
		return map[string]bool{"ok": true}, s.Eng.St.PutCalendar(c)
	}))
	h("GET /api/cal/events", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		from, err1 := time.Parse(time.RFC3339, q("from"))
		to, err2 := time.Parse(time.RFC3339, q("to"))
		if err1 != nil || err2 != nil || !to.After(from) || to.Sub(from) > 400*24*time.Hour {
			return nil, errors.New("Choose a start and an end, at most a year and a bit apart.")
		}
		cs, err := s.calendars()
		if err != nil {
			return nil, err
		}
		var shown []string
		for _, c := range cs {
			if !c.Hidden {
				shown = append(shown, c.ID)
			}
		}
		if len(shown) == 0 {
			return []localcal.Occurrence{}, nil
		}
		evs, err := s.Eng.St.CalendarEvents(false, shown...)
		if err != nil {
			return nil, err
		}
		out := localcal.Between(evs, from, to)
		if out == nil {
			out = []localcal.Occurrence{}
		}
		return out, nil
	}))
	h("GET /api/cal/event", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		e, ok := s.Eng.St.CalendarEvent(q("id"))
		if !ok {
			return nil, localcal.ErrNoEvent
		}
		return e, nil
	}))
	h("POST /api/cal/event/save", call(s, func(ctx context.Context, in eventIn) (any, error) {
		return s.saveEvent(in)
	}))
	h("POST /api/cal/event/remove", call(s, func(ctx context.Context, in struct{ Key, Scope string }) (any, error) {
		id, orig, rep := localcal.SplitKey(in.Key)
		e, ok := s.Eng.St.CalendarEvent(id)
		if !ok {
			return nil, localcal.ErrNoEvent
		}
		if !rep {
			orig = e.Start
		}
		es, err := localcal.Remove(e, orig, localcal.ParseScope(in.Scope), time.Now())
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "id": id}, s.Eng.St.PutCalendarEvents(es...)
	}))
	h("POST /api/cal/event/restore", call(s, func(ctx context.Context, in struct{ ID string }) (any, error) {
		e, ok := s.Eng.St.CalendarEvent(in.ID)
		if !ok {
			return nil, localcal.ErrNoEvent
		}
		return map[string]bool{"ok": true}, s.Eng.St.PutCalendarEvents(localcal.Restore(e, time.Now()))
	}))
	h("GET /api/cal/removed", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		evs, err := s.Eng.St.CalendarEvents(true)
		if err != nil {
			return nil, err
		}
		out := []localcal.Event{}
		for _, e := range evs {
			if e.Removed != nil {
				out = append(out, e)
			}
		}
		return out, nil
	}))
	h("POST /api/cal/import", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
		if err != nil {
			fail(w, 400, err)
			return
		}
		cal := r.URL.Query().Get("calendar")
		cs, err := s.calendars()
		if err != nil {
			fail(w, 500, err)
			return
		}
		if cal == "" {
			cal = cs[0].ID
		}
		c, ok := findCal(cs, cal)
		if !ok || c.Source != "local" && c.Source != "" {
			fail(w, 400, errors.New("Pick one of your own calendars to bring the events into."))
			return
		}
		evs, err := localcal.ParseICS(string(body), cal, s.zone(r.URL.Query().Get("tz")), time.Now())
		if err != nil {
			fail(w, 400, err)
			return
		}
		// an event that is already here (same id) is replaced by the file's, and one the file brings new is added: nothing is dropped
		for i := range evs {
			evs[i].Dirty = true
			if old, ok := s.Eng.St.CalendarEvent(evs[i].ID); ok {
				evs[i].Calendar = old.Calendar
				evs[i].RemoteHref, evs[i].RemoteETag = old.RemoteHref, old.RemoteETag
			}
		}
		if err := s.Eng.St.PutCalendarEvents(evs...); err != nil {
			fail(w, 500, err)
			return
		}
		writeJSON(w, map[string]any{"imported": len(evs)})
	})
	h("GET /api/cal/export", func(w http.ResponseWriter, r *http.Request) {
		cs, err := s.calendars()
		if err != nil {
			fail(w, 500, err)
			return
		}
		name := "Halyard"
		var ids []string
		if id := r.URL.Query().Get("calendar"); id != "" {
			c, ok := findCal(cs, id)
			if !ok {
				fail(w, 404, errors.New("That calendar is not here."))
				return
			}
			name, ids = c.Name, []string{id}
		}
		evs, err := s.Eng.St.CalendarEvents(false, ids...)
		if err != nil {
			fail(w, 500, err)
			return
		}
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+safeName(name)+`.ics"`)
		_, _ = io.WriteString(w, localcal.ICS(name, evs))
	})
}

func findCal(cs []store.Calendar, id string) (store.Calendar, bool) {
	for _, c := range cs {
		if c.ID == id {
			return c, true
		}
	}
	return store.Calendar{}, false
}

func safeName(n string) string {
	var b strings.Builder
	for _, r := range n {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "calendar"
	}
	return b.String()
}

func (s *Server) saveEvent(in eventIn) (any, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, errors.New("Give the event a title.")
	}
	loc := s.zone(in.TZ)
	start, err := parseWhen(in.Start, in.AllDay, loc)
	if err != nil {
		return nil, errors.New("The start is not a date and time.")
	}
	end := start.Add(time.Hour)
	if in.AllDay {
		end = start.Add(24 * time.Hour)
	}
	if strings.TrimSpace(in.End) != "" {
		if end, err = parseWhen(in.End, in.AllDay, loc); err != nil {
			return nil, errors.New("The end is not a date and time.")
		}
		if in.AllDay {
			// the window sends the last day shown; the event ends the day after it
			end = end.Add(24 * time.Hour)
		}
	}
	if end.Before(start) {
		return nil, errors.New("The event cannot end before it starts.")
	}
	rule, err := in.rule(start, loc)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tz := ""
	if !in.AllDay {
		tz = loc.String()
	}
	if in.Key == "" && in.ID == "" {
		cs, err := s.calendars()
		if err != nil {
			return nil, err
		}
		cal := in.Calendar
		if cal == "" {
			cal = cs[0].ID
		}
		c, ok := findCal(cs, cal)
		if !ok {
			return nil, errors.New("That calendar is not here.")
		}
		if c.Source != "local" && c.Source != "" {
			// events on a server's calendar go to that server through the sync, which has its own rules
			if err := s.serverCalendarWritable(c); err != nil {
				return nil, err
			}
		}
		e := localcal.Event{ID: localcal.NewID(), Calendar: cal, Title: title, Notes: in.Notes, Place: in.Place, Start: start, End: end, AllDay: in.AllDay,
			TZ: tz, Rule: rule, Attendees: in.Guests, Dirty: true, Updated: now}
		return e, s.Eng.St.PutCalendarEvents(e)
	}
	key := in.Key
	if key == "" {
		key = in.ID
	}
	id, orig, rep := localcal.SplitKey(key)
	e, ok := s.Eng.St.CalendarEvent(id)
	if !ok {
		return nil, localcal.ErrNoEvent
	}
	if !rep {
		orig = e.Start
	}
	p := localcal.Patch{Title: &title, Notes: &in.Notes, Place: &in.Place, Start: &start, End: &end, AllDay: &in.AllDay, Rule: &rule}
	if in.Guests != nil {
		p.Attendees = &in.Guests
	}
	if in.Calendar != "" && in.Calendar != e.Calendar && !rep {
		cs, _ := s.calendars()
		if _, ok := findCal(cs, in.Calendar); !ok {
			return nil, errors.New("That calendar is not here.")
		}
		e.Calendar = in.Calendar
	}
	es, err := localcal.Edit(e, orig, localcal.ParseScope(in.Scope), p, now)
	if err != nil {
		return nil, err
	}
	if err := s.Eng.St.PutCalendarEvents(es...); err != nil {
		return nil, err
	}
	return es[len(es)-1], nil
}

// serverCalendarWritable says whether an event can be put on a calendar a server holds. Until the sync for that server is on, it cannot.
func (s *Server) serverCalendarWritable(c store.Calendar) error {
	return fmt.Errorf("%s is kept by a server. Add the event to one of your own calendars for now.", c.Name)
}

func (s *Server) hearthConnected() bool {
	_, err := s.hearth()
	return err == nil
}
