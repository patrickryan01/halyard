package localcal

import (
	"strings"
	"testing"
	"time"
)

func ny(t *testing.T) *time.Location {
	l, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no zone data")
	}
	return l
}

func weekly(t *testing.T) Event {
	l := ny(t)
	s := time.Date(2026, 3, 2, 9, 0, 0, 0, l) // a Monday
	return Event{ID: "a@t", Calendar: "c", Title: "Standup", Start: s, End: s.Add(30 * time.Minute), TZ: l.String(), Rule: "FREQ=WEEKLY;BYDAY=MO"}
}

func TestWeeklyKeepsNineAcrossTheClockChange(t *testing.T) {
	e := weekly(t)
	l := ny(t)
	os, err := e.Expand(time.Date(2026, 3, 1, 0, 0, 0, 0, l), time.Date(2026, 3, 31, 0, 0, 0, 0, l))
	if err != nil || len(os) != 5 {
		t.Fatalf("want 5 mondays, got %d %v", len(os), err)
	}
	for _, o := range os {
		if h := o.Start.In(l).Hour(); h != 9 {
			t.Fatalf("%v is at %d, want 9", o.Start, h)
		}
	}
}

func TestRemoveScopes(t *testing.T) {
	e := weekly(t)
	l := ny(t)
	second := e.Start.AddDate(0, 0, 7)
	now := time.Now()
	r, err := Remove(e, second, ScopeThis, now)
	if err != nil || len(r) != 1 || len(r[0].Skips) != 1 {
		t.Fatalf("this: %v %+v", err, r)
	}
	os, _ := r[0].Expand(time.Date(2026, 3, 1, 0, 0, 0, 0, l), time.Date(2026, 3, 31, 0, 0, 0, 0, l))
	if len(os) != 4 {
		t.Fatalf("after removing one, want 4, got %d", len(os))
	}
	r, _ = Remove(e, second, ScopeFollowing, now)
	os, _ = r[0].Expand(time.Date(2026, 3, 1, 0, 0, 0, 0, l), time.Date(2026, 6, 1, 0, 0, 0, 0, l))
	if len(os) != 1 {
		t.Fatalf("following: want 1 left, got %d", len(os))
	}
	r, _ = Remove(e, second, ScopeAll, now)
	if r[0].Removed == nil || !r[0].Dirty {
		t.Fatalf("all: want archived and dirty, got %+v", r[0])
	}
	os, _ = r[0].Expand(time.Date(2026, 3, 1, 0, 0, 0, 0, l), time.Date(2026, 6, 1, 0, 0, 0, 0, l))
	if len(os) != 0 {
		t.Fatal("an archived event must show nothing")
	}
	back := Restore(r[0], now)
	if back.Removed != nil {
		t.Fatal("restore must bring it back")
	}
}

func TestEditThisFollowingAll(t *testing.T) {
	e := weekly(t)
	l := ny(t)
	third := e.Start.AddDate(0, 0, 14)
	now := time.Now()
	title := "Planning"
	r, err := Edit(e, third, ScopeThis, Patch{Title: &title}, now)
	if err != nil || len(r) != 1 || len(r[0].Changes) != 1 {
		t.Fatalf("this: %v %+v", err, r)
	}
	os, _ := r[0].Expand(time.Date(2026, 3, 1, 0, 0, 0, 0, l), time.Date(2026, 3, 31, 0, 0, 0, 0, l))
	if os[2].Title != "Planning" || !os[2].Changed || os[1].Title != "Standup" {
		t.Fatalf("only the third should change: %+v", os)
	}
	r, err = Edit(e, third, ScopeFollowing, Patch{Title: &title}, now)
	if err != nil || len(r) != 2 || r[0].ID == r[1].ID {
		t.Fatalf("following: %v %+v", err, r)
	}
	a, _ := r[0].Expand(time.Date(2026, 3, 1, 0, 0, 0, 0, l), time.Date(2026, 4, 30, 0, 0, 0, 0, l))
	b, _ := r[1].Expand(time.Date(2026, 3, 1, 0, 0, 0, 0, l), time.Date(2026, 4, 30, 0, 0, 0, 0, l))
	if len(a) != 2 || a[0].Title != "Standup" || b[0].Title != "Planning" || !b[0].Start.Equal(third) {
		t.Fatalf("split wrong: %d %d", len(a), len(b))
	}
	ns := third.Add(time.Hour)
	r, _ = Edit(e, third, ScopeAll, Patch{Start: &ns}, now)
	if got := r[0].Start.In(l); got.Hour() != 10 || got.Day() != 2 {
		t.Fatalf("all: the series should start at 10 on the 2nd, got %v", got)
	}
}

func TestCountSurvivesASplit(t *testing.T) {
	e := weekly(t)
	e.Rule = "FREQ=WEEKLY;BYDAY=MO;COUNT=6"
	l := ny(t)
	r, _ := Edit(e, e.Start.AddDate(0, 0, 14), ScopeFollowing, Patch{}, time.Now())
	all := time.Date(2027, 1, 1, 0, 0, 0, 0, l)
	a, _ := r[0].Expand(time.Date(2026, 1, 1, 0, 0, 0, 0, l), all)
	b, _ := r[1].Expand(time.Date(2026, 1, 1, 0, 0, 0, 0, l), all)
	if len(a)+len(b) != 6 {
		t.Fatalf("six in all, got %d and %d", len(a), len(b))
	}
}

func TestICSRoundTrip(t *testing.T) {
	e := weekly(t)
	e.Notes = "Bring, the; notes\nline two"
	e.Reminders = []int{10}
	e.Attendees = []Attendee{{Name: "Sam", Email: "sam@example.test", Response: "yes"}}
	third := e.Start.AddDate(0, 0, 14)
	title := "Planning"
	r, _ := Edit(e, third, ScopeThis, Patch{Title: &title}, time.Now())
	r2, _ := Remove(r[0], e.Start.AddDate(0, 0, 7), ScopeThis, time.Now())
	text := ICS("Work", r2)
	if !strings.Contains(text, "\r\n") || !strings.Contains(text, "RECURRENCE-ID") || !strings.Contains(text, "EXDATE") || !strings.Contains(text, "TRIGGER:-PT10M") {
		t.Fatalf("missing parts:\n%s", text)
	}
	back, err := ParseICS(text, "c", time.UTC, time.Now())
	if err != nil || len(back) != 1 {
		t.Fatalf("%v %d", err, len(back))
	}
	g := back[0]
	if g.Title != "Standup" || g.Notes != e.Notes || g.Rule != e.Rule || len(g.Skips) != 1 || len(g.Changes) != 1 || g.Changes[0].Title != "Planning" ||
		len(g.Reminders) != 1 || g.Reminders[0] != 10 || len(g.Attendees) != 1 || g.Attendees[0].Response != "yes" || g.TZ != "America/New_York" || !g.Start.Equal(e.Start) {
		t.Fatalf("round trip lost something: %+v", g)
	}
}

func TestAllDayAndEmptyFile(t *testing.T) {
	txt := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:x\r\nDTSTART;VALUE=DATE:20260704\r\nSUMMARY:Holiday\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	ev, err := ParseICS(txt, "c", time.UTC, time.Now())
	if err != nil || !ev[0].AllDay || ev[0].End.Sub(ev[0].Start) != 24*time.Hour {
		t.Fatalf("%v %+v", err, ev)
	}
	if _, err := ParseICS("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n", "c", nil, time.Now()); err == nil {
		t.Fatal("an empty file must say so")
	}
}

func TestBadScopeIsOnlyThis(t *testing.T) {
	if ParseScope("everything") != ScopeThis || ParseScope("ALL") != ScopeAll {
		t.Fatal("scope words")
	}
}

func TestHolidays(t *testing.T) {
	from, to := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	us := HolidayOccurrences(HolidaysUS, from, to)
	var names []string
	for _, o := range us {
		names = append(names, o.Title+" "+o.Start.Format("01-02"))
		if !o.AllDay || !o.Holiday {
			t.Fatal("a holiday is an all day, built in entry")
		}
	}
	got := strings.Join(names, "|")
	if !strings.Contains(got, "Christmas Day 12-25") || !strings.Contains(got, "New Year's Day 01-01") {
		t.Fatalf("US holidays: %s", got)
	}
	// 1 January 2028 is a Saturday: the office is closed on Friday 31 December 2027, and that day shows too
	obs := HolidayOccurrences(HolidaysUS, time.Date(2027, 12, 20, 0, 0, 0, 0, time.UTC), time.Date(2028, 1, 5, 0, 0, 0, 0, time.UTC))
	if len(obs) < 3 {
		t.Fatalf("an observed day shows beside the holiday: %+v", obs)
	}
	if CountryOfLocale("es_MX.UTF-8") != "MX" || CountryOfLocale("en-US") != "US" || CountryOfLocale("C") != "" || CountryOfLocale("en_GB") != "" {
		t.Fatal("locale country")
	}
}

func TestDueRemindersFireOncePerOccurrence(t *testing.T) {
	e := weekly(t)
	e.Reminders = []int{10, 0}
	l := ny(t)
	mon := time.Date(2026, 3, 9, 9, 0, 0, 0, l)
	got := DueReminders([]Event{e}, mon.Add(-11*time.Minute), mon.Add(time.Minute))
	if len(got) != 2 || got[0].Mins != 10 || got[1].Mins != 0 || !got[0].At.Equal(mon.Add(-10*time.Minute)) {
		t.Fatalf("%+v", got)
	}
	if got[0].Key == got[1].Key && got[0].Mins == got[1].Mins {
		t.Fatal("two reminders are two entries")
	}
	if n := len(DueReminders([]Event{e}, mon.Add(time.Minute), mon.Add(time.Hour))); n != 0 {
		t.Fatalf("a reminder that already passed does not fire again: %d", n)
	}
	removed := e
	now := time.Now()
	removed.Removed = &now
	if len(DueReminders([]Event{removed}, mon.Add(-time.Hour), mon)) != 0 {
		t.Fatal("a removed event reminds nobody")
	}
}

func TestMovingASeriesAcrossDaysMovesItsRepeatDays(t *testing.T) {
	e := weekly(t) // Mondays
	l := ny(t)
	tue := e.Start.AddDate(0, 0, 1)
	r, err := Edit(e, e.Start, ScopeAll, Patch{Start: &tue}, time.Now())
	if err != nil || !strings.Contains(r[0].Rule, "BYDAY=TU") {
		t.Fatalf("%v %q", err, r[0].Rule)
	}
	os, _ := r[0].Expand(time.Date(2026, 3, 1, 0, 0, 0, 0, l), time.Date(2026, 3, 31, 0, 0, 0, 0, l))
	if len(os) != 4 || os[0].Start.In(l).Day() != 3 {
		t.Fatalf("Tuesdays now: %d %v", len(os), os)
	}
	m := Event{ID: "m", Start: time.Date(2026, 3, 10, 9, 0, 0, 0, l), End: time.Date(2026, 3, 10, 10, 0, 0, 0, l), TZ: l.String(), Rule: "FREQ=MONTHLY;BYDAY=2TU"}
	w := m.Start.AddDate(0, 0, 1)
	r, _ = Edit(m, m.Start, ScopeAll, Patch{Start: &w}, time.Now())
	if !strings.Contains(r[0].Rule, "BYDAY=2WE") {
		t.Fatalf("the second Wednesday: %q", r[0].Rule)
	}
	d := Event{ID: "d", Start: time.Date(2026, 3, 12, 9, 0, 0, 0, l), End: time.Date(2026, 3, 12, 10, 0, 0, 0, l), TZ: l.String(), Rule: "FREQ=MONTHLY;BYMONTHDAY=12"}
	w = d.Start.AddDate(0, 0, 2)
	r, _ = Edit(d, d.Start, ScopeAll, Patch{Start: &w}, time.Now())
	if !strings.Contains(r[0].Rule, "BYMONTHDAY=14") {
		t.Fatalf("the 14th: %q", r[0].Rule)
	}
}

func TestInviteMessages(t *testing.T) {
	e := weekly(t)
	e.Organizer = "me@x.test"
	e.Attendees = []Attendee{{Name: "Sam", Email: "sam@x.test"}}
	req := ICSInvite("REQUEST", e)
	if !strings.Contains(req, "METHOD:REQUEST") || !strings.Contains(req, "ORGANIZER:mailto:me@x.test") || !strings.Contains(req, "RSVP=TRUE") || !strings.Contains(req, "mailto:sam@x.test") {
		t.Fatalf("a request asks every guest for an answer:\n%s", req)
	}
	c := ICSInvite("CANCEL", e)
	if !strings.Contains(c, "METHOD:CANCEL") || !strings.Contains(c, "STATUS:CANCELLED") {
		t.Fatalf("a cancel says it is cancelled:\n%s", c)
	}
	back, err := ParseICS(req, "c", time.UTC, time.Now())
	if err != nil || back[0].Attendees[0].Email != "sam@x.test" {
		t.Fatalf("%v %+v", err, back)
	}
}
