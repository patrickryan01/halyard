package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/localcal"
	"github.com/patrickryan01/halyard/internal/mailtypes"
	"github.com/patrickryan01/halyard/internal/store"
)

// The calendar on this computer: calendars, events with repeats, import and export. It works with no server of any kind; a server's
// calendar (Hearth, CalDAV) is another source that fills the same lists.

const defaultCalendarID = "mine"

var calendarColors = []string{"#4f8df7", "#e8710a", "#188038", "#a142f4", "#d93025", "#12b5cb", "#f538a0", "#7cb342"}

var holidayColors = map[string]string{localcal.HolidaysUS: "#0b8043", localcal.HolidaysMX: "#e8710a", localcal.HolidaysAR: "#12b5cb", localcal.HolidaysCL: "#a142f4", localcal.HolidaysBO: "#9e9d24"}

func localeCountry() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if c := localcal.CountryOfLocale(os.Getenv(k)); c != "" {
			return c
		}
	}
	// Windows and macOS keep the person's region in the system, not in the environment
	return localcal.CountryOfLocale(platformLocale())
}

// calendars lists every calendar: the person's own, then the built-in holiday calendars. Both are made the first time they are asked for,
// so the calendar opens ready to use. The holiday calendars start ticked for the country the computer is set to.
func (s *Server) calendars() ([]store.Calendar, error) {
	cs, err := s.Eng.St.Calendars()
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	local := false
	for _, c := range cs {
		have[c.ID] = true
		local = local || c.Source == "local" || c.Source == ""
	}
	var add []store.Calendar
	if !local {
		add = append(add, store.Calendar{ID: defaultCalendarID, Name: "My calendar", Color: calendarColors[0], Source: "local"})
	}
	here := localeCountry()
	for _, h := range localcal.HolidayCalendars {
		if !have[h.Key] {
			add = append(add, store.Calendar{ID: h.Key, Name: h.Name, Color: holidayColors[h.Key], Source: "holiday", Hidden: h.Country != here})
		}
	}
	for _, c := range add {
		if err := s.Eng.St.PutCalendar(c); err != nil {
			return nil, err
		}
	}
	if len(add) > 0 {
		return s.Eng.St.Calendars()
	}
	return cs, nil
}

func localCalendars(cs []store.Calendar) (n int) {
	for _, c := range cs {
		if c.Source == "local" || c.Source == "" {
			n++
		}
	}
	return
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
	// Reminders are minutes before the start. Left out, a new timed event is given the usual ten minutes; an empty list is no reminder.
	Reminders *[]int `json:"reminders"`
	// From is the account invitations are sent from, when the event has guests; empty is the first account.
	From string `json:"from"`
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
		return map[string]any{"calendars": cs, "hearth": s.hearthConnected(), "sync": s.calSyncStatus(), "zone": s.zoneState()}, nil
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
		if c.Source == "holiday" {
			// a holiday calendar is only ever unticked, which the calendar's own save does
			return nil, errors.New("Holiday calendars stay on the list. Untick one to hide it.")
		}
		if localCalendars(cs) == 1 {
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
		var evs []localcal.Event
		if len(shown) > 0 {
			if evs, err = s.Eng.St.CalendarEvents(false, shown...); err != nil {
				return nil, err
			}
		}
		out := localcal.Between(evs, from, to)
		for _, c := range cs {
			if c.Source == "holiday" && !c.Hidden {
				out = append(out, localcal.HolidayOccurrences(c.ID, from, to)...)
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
		if out == nil {
			out = []localcal.Occurrence{}
		}
		return out, nil
	}))
	// Hearth's own calendar page, for what only Hearth's service can do (guests, find a time, sharing, the executive views): the same loopback
	// door the chat and the editors use, so it is Hearth's page itself and follows Hearth's releases.
	h("GET /api/hearth/calendar", func(w http.ResponseWriter, r *http.Request) {
		if _, err := s.hearth(); err != nil {
			writeJSON(w, map[string]any{"connected": false})
			return
		}
		d, err := s.editorDoor()
		if err != nil {
			fail(w, 400, err)
			return
		}
		writeJSON(w, map[string]any{"connected": true, "frame": d.URL("/calendar?v=month")})
	})
	h("POST /api/cal/invite/apply", call(s, func(ctx context.Context, in struct{ ID string }) (any, error) { return s.applyInvite(ctx, in.ID) }))
	h("POST /api/cal/invite", call(s, func(ctx context.Context, in struct{ ID, Calendar string }) (any, error) {
		return s.addInvite(ctx, in.ID, in.Calendar)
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
	// Drag and resize: only the time changes. Nothing else of the event, its repeat included, is sent or touched.
	h("POST /api/cal/event/move", call(s, func(ctx context.Context, in struct {
		Key, Scope, Start, End string
		AllDay                 bool
	}) (any, error) {
		return s.moveEvent(in.Key, in.Scope, in.Start, in.End, in.AllDay)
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
		if err := s.putEvents(es...); err != nil {
			return nil, err
		}
		if es[0].Removed != nil {
			s.mailGuests(es[0], nil, "CANCEL", "")
		}
		return map[string]any{"ok": true, "id": id}, nil
	}))
	h("POST /api/cal/event/restore", call(s, func(ctx context.Context, in struct{ ID string }) (any, error) {
		e, ok := s.Eng.St.CalendarEvent(in.ID)
		if !ok {
			return nil, localcal.ErrNoEvent
		}
		return map[string]bool{"ok": true}, s.putEvents(localcal.Restore(e, time.Now()))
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
		if err := s.putEvents(evs...); err != nil {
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
		if c.Source == "holiday" {
			return nil, s.serverCalendarWritable(c)
		}
		e := localcal.Event{ID: localcal.NewID(), Calendar: cal, Title: title, Notes: in.Notes, Place: in.Place, Start: start, End: end, AllDay: in.AllDay,
			TZ: tz, Rule: rule, Attendees: in.Guests, Dirty: true, Updated: now}
		switch {
		case in.Reminders != nil:
			e.Reminders = cleanReminders(*in.Reminders)
		case !in.AllDay:
			e.Reminders = []int{10}
		}
		if err := s.putEvents(e); err != nil {
			return nil, err
		}
		s.mailGuests(e, nil, "REQUEST", in.From)
		return e, nil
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
	if in.Reminders != nil {
		rs := cleanReminders(*in.Reminders)
		p.Reminders = &rs
	}
	if in.Calendar != "" && in.Calendar != e.Calendar && !rep {
		cs, _ := s.calendars()
		if _, ok := findCal(cs, in.Calendar); !ok {
			return nil, errors.New("That calendar is not here.")
		}
		e.Calendar = in.Calendar
	}
	before := e.Attendees
	es, err := localcal.Edit(e, orig, localcal.ParseScope(in.Scope), p, now)
	if err != nil {
		return nil, err
	}
	if err := s.putEvents(es...); err != nil {
		return nil, err
	}
	// guests are told what changed; a guest taken off the list is told it is off
	last := es[len(es)-1]
	s.mailGuests(last, before, "REQUEST", in.From)
	return last, nil
}

// serverCalendarWritable says whether an event can be put on a calendar a server holds. Until the sync for that server is on, it cannot.
func (s *Server) serverCalendarWritable(c store.Calendar) error {
	if c.Source == "holiday" {
		return errors.New("Holidays are built in and cannot be changed.")
	}
	return fmt.Errorf("%s cannot take new events.", c.Name)
}

func (s *Server) hearthConnected() bool {
	_, err := s.hearth()
	return err == nil
}

// addInvite puts the event of a message's invitation on a calendar of the person's own, so an invitation works with no calendar server.
// The event keeps the sender's id, so adding it again, or a changed invitation, replaces it and never makes a second copy.
func (s *Server) addInvite(ctx context.Context, messageID, calendarID string) (any, error) {
	inv, err := s.Eng.Invite(ctx, messageID)
	if err != nil {
		return nil, err
	}
	if len(inv.Events) == 0 {
		return nil, errors.New("That message has no event in it.")
	}
	cs, err := s.calendars()
	if err != nil {
		return nil, err
	}
	var cal *store.Calendar
	for i := range cs {
		if (calendarID == "" || cs[i].ID == calendarID) && (cs[i].Source == "local" || cs[i].Source == "") {
			cal = &cs[i]
			break
		}
	}
	if cal == nil {
		return nil, errors.New("Pick one of your own calendars.")
	}
	ie := inv.Events[0]
	e := localcal.Event{ID: ie.UID, Calendar: cal.ID, Title: ie.Summary, Notes: ie.Description, Place: ie.Location, Start: ie.Start, End: ie.End, AllDay: ie.AllDay,
		Rule: strings.TrimPrefix(ie.Recurrence, "RRULE:"), Organizer: ie.Organizer.Email, Sequence: ie.Sequence, Dirty: true, Updated: time.Now()}
	if e.ID == "" {
		e.ID = localcal.NewID()
	}
	if !e.AllDay {
		if n := ie.Start.Location().String(); n != "UTC" && n != "Local" {
			e.TZ = n
		}
	}
	if e.Title == "" {
		e.Title = "(no title)"
	}
	for _, a := range ie.Attendees {
		r := map[string]string{"ACCEPTED": "yes", "DECLINED": "no", "TENTATIVE": "maybe"}[strings.ToUpper(a.PartStat)]
		if r == "" {
			r = "needs"
		}
		e.Attendees = append(e.Attendees, localcal.Attendee{Name: a.Name, Email: a.Email, Response: r})
	}
	if old, ok := s.Eng.St.CalendarEvent(e.ID); ok {
		// the same invitation again: the sender's changes replace the event, and what this person changed on a repeat stays
		e.Calendar, e.Changes, e.Skips, e.Reminders, e.RemoteHref, e.RemoteETag = old.Calendar, old.Changes, old.Skips, old.Reminders, old.RemoteHref, old.RemoteETag
		e.Removed = nil
	}
	return e, s.putEvents(e)
}

// putEvents saves events and asks the server sync to send them, so a change reaches Hearth or the CalDAV server within a moment.
func (s *Server) putEvents(es ...localcal.Event) error {
	if err := s.Eng.St.PutCalendarEvents(es...); err != nil {
		return err
	}
	kickCalendarSync()
	return nil
}

// cleanReminders keeps sensible, distinct lead times: none longer than four weeks, none negative.
func cleanReminders(in []int) []int {
	seen := map[int]bool{}
	out := []int{}
	for _, m := range in {
		if m < 0 || m > 4*7*24*60 || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	return out
}

// moveEvent changes when one occurrence, the following ones or all of an event happen. start and end are RFC 3339 instants; for an all day
// event they are dates and end is the day after the last day. It answers with what a window needs to put the change back.
func (s *Server) moveEvent(key, scope, startS, endS string, allDay bool) (any, error) {
	id, orig, rep := localcal.SplitKey(key)
	e, ok := s.Eng.St.CalendarEvent(id)
	if !ok {
		return nil, localcal.ErrNoEvent
	}
	if e.AllDay != allDay {
		return nil, errors.New("Changing between all day and timed is done in the change box.")
	}
	cs, _ := s.calendars()
	if c, ok := findCal(cs, e.Calendar); ok && c.Source == "holiday" {
		return nil, errors.New("Holidays are built in and cannot be changed.")
	}
	start, err := parseWhen(startS, allDay, time.Local)
	if err != nil {
		return nil, errors.New("The new start is not a date and time.")
	}
	end, err := parseWhen(endS, allDay, time.Local)
	if err != nil || !end.After(start) {
		return nil, errors.New("The event has to end after it starts.")
	}
	if !rep {
		orig = e.Start
	}
	es, err := localcal.Edit(e, orig, localcal.ParseScope(scope), localcal.Patch{Start: &start, End: &end}, time.Now())
	if err != nil {
		return nil, err
	}
	if err := s.putEvents(es...); err != nil {
		return nil, err
	}
	last := es[len(es)-1]
	return map[string]any{"ok": true, "id": last.ID, "repeats": last.Rule != "", "scope": string(localcal.ParseScope(scope))}, nil
}

// mailGuests sends the invitation (REQUEST) or the cancel to an event's guests, from the person's own mail account, as a message every
// calendar understands. before is the guest list the event had, so a guest who was taken off is sent a cancel. Nothing is sent for an event
// with no guests, an event on a server calendar (the server tells its guests), or when there is no mail account to send from.
func (s *Server) mailGuests(e localcal.Event, before []localcal.Attendee, method, from string) {
	if len(e.Attendees) == 0 && len(before) == 0 {
		return
	}
	cs, _ := s.calendars()
	if c, ok := findCal(cs, e.Calendar); ok && c.Source != "local" && c.Source != "" {
		return
	}
	accts, err := s.Eng.St.Accounts()
	if err != nil || len(accts) == 0 {
		return
	}
	acct := accts[0]
	for _, a := range accts {
		if from != "" && a.ID == from {
			acct = a
		}
	}
	if e.Organizer == "" || (from != "" && !strings.EqualFold(e.Organizer, acct.Email)) {
		e.Organizer = acct.Email
		_ = s.Eng.St.PutCalendarEvents(e)
	}
	send := func(to []localcal.Attendee, m string, ev localcal.Event, verb string) {
		if len(to) == 0 {
			return
		}
		var rcpt []mailtypes.Address
		for _, a := range to {
			if a.Email != "" && !strings.EqualFold(a.Email, acct.Email) {
				rcpt = append(rcpt, mailtypes.Address{Name: a.Name, Email: a.Email})
			}
		}
		if len(rcpt) == 0 {
			return
		}
		when := ev.Start.Local().Format("Mon Jan 2, 15:04")
		if ev.AllDay {
			when = ev.Start.Format("Mon Jan 2") + ", all day"
		}
		body := verb + ": " + ev.Title + "\n" + when + "\n"
		if ev.Place != "" {
			body += ev.Place + "\n"
		}
		o := mailtypes.Outgoing{AccountID: acct.ID, From: mailtypes.Address{Name: acct.Name, Email: acct.Email}, To: rcpt, Subject: verb + ": " + ev.Title, BodyText: body,
			Attachments: []mailtypes.OutAttachment{{Filename: "invite.ics", ContentType: "text/calendar; method=" + m + "; charset=utf-8", Data: []byte(localcal.ICSInvite(m, ev))}}}
		if _, err := s.Eng.SendAfter(o, 0); err != nil {
			log.Printf("calendar invitation not sent: %v", err)
		}
	}
	switch method {
	case "CANCEL":
		send(e.Attendees, "CANCEL", e, "Cancelled")
	default:
		verb := "Invitation"
		if len(before) > 0 {
			verb = "Updated invitation"
		}
		send(e.Attendees, "REQUEST", e, verb)
		// guests who were on the list and are not now are told it is off for them
		now := map[string]bool{}
		for _, a := range e.Attendees {
			now[strings.ToLower(a.Email)] = true
		}
		var gone []localcal.Attendee
		for _, a := range before {
			if !now[strings.ToLower(a.Email)] {
				gone = append(gone, a)
			}
		}
		send(gone, "CANCEL", e, "Cancelled")
	}
}

// applyInvite records what an invitation message says on the person's calendar: a guest's answer (METHOD REPLY) on the event they sent, or a
// cancel (METHOD CANCEL) on the event they were invited to, which is archived, not deleted.
func (s *Server) applyInvite(ctx context.Context, messageID string) (any, error) {
	inv, err := s.Eng.Invite(ctx, messageID)
	if err != nil {
		return nil, err
	}
	if len(inv.Events) == 0 {
		return nil, errors.New("That message has no event in it.")
	}
	ie := inv.Events[0]
	e, ok := s.Eng.St.CalendarEvent(ie.UID)
	if !ok {
		return nil, errors.New("That event is not on your calendar.")
	}
	switch inv.Method {
	case "REPLY":
		got := 0
		for _, a := range ie.Attendees {
			r := map[string]string{"ACCEPTED": "yes", "DECLINED": "no", "TENTATIVE": "maybe"}[strings.ToUpper(a.PartStat)]
			if r == "" {
				continue
			}
			for i := range e.Attendees {
				if strings.EqualFold(e.Attendees[i].Email, a.Email) {
					e.Attendees[i].Response = r
					got++
				}
			}
		}
		if got == 0 {
			return nil, errors.New("That answer is from someone who is not a guest of the event.")
		}
		e.Dirty, e.Updated = true, time.Now()
		return e, s.putEvents(e)
	case "CANCEL":
		now := time.Now()
		e.Removed, e.Dirty, e.Updated = &now, true, now
		return e, s.putEvents(e)
	}
	return nil, errors.New("Only an answer or a cancel is recorded this way.")
}
