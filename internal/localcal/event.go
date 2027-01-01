// Package localcal is the calendar that lives on this computer: events with repeats, the three ways to change or remove a repeating event
// (this one, this and the following, all), reminders, guests, and the iCalendar reader and writer that move events in and out. It has no
// network in it. Halyard's Hearth and CalDAV sync sit on top and hand it whole events.
package localcal

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"time"
)

// Scope says which events of a repeating one a change or a removal reaches.
type Scope string

const (
	ScopeThis      Scope = "this"
	ScopeFollowing Scope = "following"
	ScopeAll       Scope = "all"
)

// ParseScope reads a scope word, and answers ScopeThis for anything it does not know, so a mistyped word never reaches every event.
func ParseScope(v string) Scope {
	switch Scope(strings.ToLower(strings.TrimSpace(v))) {
	case ScopeAll:
		return ScopeAll
	case ScopeFollowing:
		return ScopeFollowing
	}
	return ScopeThis
}

// Attendee is one guest of an event.
type Attendee struct {
	Name     string `json:"name,omitempty"`
	Email    string `json:"email"`
	Response string `json:"response,omitempty"` // needs, yes, no, maybe
}

// Change is one occurrence of a repeating event that was changed on its own.
type Change struct {
	Original time.Time `json:"original"`
	Title    string    `json:"title"`
	Notes    string    `json:"notes,omitempty"`
	Place    string    `json:"place,omitempty"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
}

// Event is one event, or the whole of a repeating one.
type Event struct {
	ID        string      `json:"id"`
	Calendar  string      `json:"calendar"`
	Title     string      `json:"title"`
	Notes     string      `json:"notes,omitempty"`
	Place     string      `json:"place,omitempty"`
	Start     time.Time   `json:"start"`
	End       time.Time   `json:"end"`
	AllDay    bool        `json:"allDay,omitempty"`
	TZ        string      `json:"tz,omitempty"` // the zone a repeating event is kept in, so 9:00 stays 9:00 across a clock change
	Rule      string      `json:"rule,omitempty"`
	Skips     []time.Time `json:"skips,omitempty"`
	Changes   []Change    `json:"changes,omitempty"`
	Reminders []int       `json:"reminders,omitempty"` // minutes before the start
	Organizer string      `json:"organizer,omitempty"`
	Attendees []Attendee  `json:"attendees,omitempty"`
	Sequence  int         `json:"sequence,omitempty"`
	Removed   *time.Time  `json:"removed,omitempty"` // archived, never gone: it can be put back
	// RemoteHref and RemoteETag say where a server holds this event; Dirty says this copy has a change the server has not seen.
	RemoteHref string    `json:"remoteHref,omitempty"`
	RemoteETag string    `json:"remoteETag,omitempty"`
	Dirty      bool      `json:"dirty,omitempty"`
	Updated    time.Time `json:"updated"`
}

// Occurrence is one showing of an event on the calendar: the event itself, or one repeat of it.
type Occurrence struct {
	Key       string     `json:"key"` // the event id, or the id and the occurrence's original start for a repeat
	ID        string     `json:"id"`
	Calendar  string     `json:"calendar"`
	Title     string     `json:"title"`
	Notes     string     `json:"notes,omitempty"`
	Place     string     `json:"place,omitempty"`
	Start     time.Time  `json:"start"`
	End       time.Time  `json:"end"`
	AllDay    bool       `json:"allDay,omitempty"`
	Original  time.Time  `json:"original"`
	Repeats   string     `json:"repeats,omitempty"`
	Changed   bool       `json:"changed,omitempty"`
	Reminders []int      `json:"reminders,omitempty"`
	Attendees []Attendee `json:"attendees,omitempty"`
	Organizer string     `json:"organizer,omitempty"`
	Holiday   bool       `json:"holiday,omitempty"` // a built-in holiday: it cannot be changed or removed
}

// ErrNoEvent is the answer to a change or removal that names nothing this event has.
var ErrNoEvent = errors.New("calendar: that event is not here")

// NewID makes an event id that is safe to use in a file name and unique anywhere.
func NewID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b) + "@halyard"
}

// Key names one occurrence.
func Key(id string, original time.Time, repeats bool) string {
	if !repeats {
		return id
	}
	return id + "#" + original.UTC().Format("20060102T150405Z")
}

// SplitKey is Key backwards: the event id and, for a repeat, its original start.
func SplitKey(key string) (string, time.Time, bool) {
	i := strings.LastIndex(key, "#")
	if i < 0 {
		return key, time.Time{}, false
	}
	t, err := time.Parse("20060102T150405Z", key[i+1:])
	if err != nil {
		return key, time.Time{}, false
	}
	return key[:i], t, true
}

func (e *Event) loc() *time.Location {
	if e.AllDay {
		return time.UTC
	}
	if e.TZ != "" {
		if l, err := time.LoadLocation(e.TZ); err == nil {
			return l
		}
	}
	return time.UTC
}

func (e *Event) dur() time.Duration {
	if e.End.After(e.Start) {
		return e.End.Sub(e.Start)
	}
	if e.AllDay {
		return 24 * time.Hour
	}
	return 0
}

// Repeats is the rule in words, or empty for an event that does not repeat.
func (e *Event) Repeats() string {
	if e.Rule == "" {
		return ""
	}
	return Describe(e.Rule, e.loc())
}

// starts lists the original starts of a repeating event that fall in [from, to), after the removed ones are taken out.
func (e *Event) starts(from, to time.Time) ([]time.Time, error) {
	if e.Rule == "" {
		return []time.Time{e.Start}, nil
	}
	r, err := ParseRule(e.Rule, e.Start, e.loc())
	if err != nil {
		return nil, err
	}
	d := e.dur()
	var out []time.Time
	skipped := map[int64]bool{}
	for _, s := range e.Skips {
		skipped[s.Unix()] = true
	}
	for _, t := range r.Between(from.Add(-d).Add(-24*time.Hour), to, true) {
		if skipped[t.Unix()] {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

// Expand lists what this event puts on the calendar between from and to, soonest first. An event that was removed puts nothing.
func (e *Event) Expand(from, to time.Time) ([]Occurrence, error) {
	if e.Removed != nil {
		return nil, nil
	}
	starts, err := e.starts(from, to)
	if err != nil {
		return nil, err
	}
	rep := e.Rule != ""
	changed := map[int64]Change{}
	for _, c := range e.Changes {
		changed[c.Original.Unix()] = c
	}
	var out []Occurrence
	for _, s := range starts {
		o := Occurrence{Key: Key(e.ID, s, rep), ID: e.ID, Calendar: e.Calendar, Title: e.Title, Notes: e.Notes, Place: e.Place,
			Start: s, End: s.Add(e.dur()), AllDay: e.AllDay, Original: s, Repeats: e.Repeats(), Reminders: e.Reminders,
			Attendees: e.Attendees, Organizer: e.Organizer}
		if c, ok := changed[s.Unix()]; ok {
			o.Title, o.Notes, o.Place, o.Start, o.End, o.Changed = c.Title, c.Notes, c.Place, c.Start, c.End, true
		}
		if !o.End.After(from) && !(o.End.Equal(o.Start) && !o.Start.Before(from)) || !o.Start.Before(to) {
			continue
		}
		out = append(out, o)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

// Patch is what a person changed about an occurrence. A nil pointer leaves a field as it was.
type Patch struct {
	Title     *string
	Notes     *string
	Place     *string
	Start     *time.Time
	End       *time.Time
	AllDay    *bool
	Rule      *string // "" makes it stop repeating
	Reminders *[]int
	Attendees *[]Attendee
}

func (p Patch) apply(e *Event) {
	if p.Title != nil {
		e.Title = *p.Title
	}
	if p.Notes != nil {
		e.Notes = *p.Notes
	}
	if p.Place != nil {
		e.Place = *p.Place
	}
	if p.AllDay != nil {
		e.AllDay = *p.AllDay
	}
	if p.Reminders != nil {
		e.Reminders = *p.Reminders
	}
	if p.Attendees != nil {
		e.Attendees = *p.Attendees
	}
}

func touch(e *Event, now time.Time) {
	e.Updated = now
	e.Dirty = true
	e.Sequence++
}

// Remove takes one occurrence, the following ones or the whole event off the calendar, and returns every event that has to be saved.
// Nothing is deleted: a removed event is archived with the time it was removed, and Restore puts it back.
func Remove(e Event, original time.Time, scope Scope, now time.Time) ([]Event, error) {
	if e.Rule == "" || scope == ScopeAll {
		e.Removed = &now
		touch(&e, now)
		return []Event{e}, nil
	}
	switch scope {
	case ScopeFollowing:
		if !original.After(e.Start) {
			e.Removed = &now
			touch(&e, now)
			return []Event{e}, nil
		}
		e.Rule = withUntil(e.Rule, original)
		e.Skips, e.Changes = keepBefore(e.Skips, e.Changes, original)
	default:
		have, err := e.starts(original, original.Add(time.Second))
		if err != nil {
			return nil, err
		}
		if len(have) == 0 {
			return nil, ErrNoEvent
		}
		e.Skips = append(e.Skips, original)
		e.Changes = dropChange(e.Changes, original)
	}
	touch(&e, now)
	return []Event{e}, nil
}

// Restore puts an archived event back.
func Restore(e Event, now time.Time) Event {
	e.Removed = nil
	touch(&e, now)
	return e
}

func keepBefore(skips []time.Time, ch []Change, cut time.Time) ([]time.Time, []Change) {
	var s []time.Time
	for _, t := range skips {
		if t.Before(cut) {
			s = append(s, t)
		}
	}
	var c []Change
	for _, x := range ch {
		if x.Original.Before(cut) {
			c = append(c, x)
		}
	}
	return s, c
}

func dropChange(ch []Change, original time.Time) []Change {
	var c []Change
	for _, x := range ch {
		if !x.Original.Equal(original) {
			c = append(c, x)
		}
	}
	return c
}

// Edit changes one occurrence, the following ones or all of an event, and returns every event that has to be saved. For "following" the
// event is split at the occurrence: the old one ends just before it and a new one carries on from it with the change.
func Edit(e Event, original time.Time, scope Scope, p Patch, now time.Time) ([]Event, error) {
	if e.Rule == "" {
		scope = ScopeAll
		original = e.Start
	}
	if scope == ScopeThis {
		have, err := e.starts(original, original.Add(time.Second))
		if err != nil {
			return nil, err
		}
		if len(have) == 0 {
			return nil, ErrNoEvent
		}
		c := Change{Original: original, Title: e.Title, Notes: e.Notes, Place: e.Place, Start: original, End: original.Add(e.dur())}
		for _, x := range e.Changes {
			if x.Original.Equal(original) {
				c = x
			}
		}
		if p.Title != nil {
			c.Title = *p.Title
		}
		if p.Notes != nil {
			c.Notes = *p.Notes
		}
		if p.Place != nil {
			c.Place = *p.Place
		}
		if p.Start != nil {
			d := c.End.Sub(c.Start)
			c.Start = *p.Start
			c.End = c.Start.Add(d)
		}
		if p.End != nil {
			c.End = *p.End
		}
		e.Changes = append(dropChange(e.Changes, original), c)
		if p.Reminders != nil {
			e.Reminders = *p.Reminders
		}
		if p.Attendees != nil {
			e.Attendees = *p.Attendees
		}
		touch(&e, now)
		return []Event{e}, nil
	}
	if scope == ScopeFollowing && original.After(e.Start) {
		before, after := e, e
		consumed := 0
		if r, err := ParseRule(e.Rule, e.Start, e.loc()); err == nil {
			consumed = len(r.Between(e.Start.Add(-time.Second), original.Add(-time.Second), true))
		}
		before.Rule = withUntil(e.Rule, original)
		before.Skips, before.Changes = keepBefore(e.Skips, e.Changes, original)
		touch(&before, now)
		after.ID = NewID()
		after.RemoteHref, after.RemoteETag = "", ""
		after.Sequence = 0
		after.Skips, after.Changes = nil, nil
		for _, t := range e.Skips {
			if !t.Before(original) {
				after.Skips = append(after.Skips, t)
			}
		}
		for _, c := range e.Changes {
			if !c.Original.Before(original) {
				after.Changes = append(after.Changes, c)
			}
		}
		d := e.dur()
		after.Start, after.End = original, original.Add(d)
		after.Rule = rebaseCount(e.Rule, consumed)
		applyAll(&after, p, original, d)
		touch(&after, now)
		return []Event{before, after}, nil
	}
	applyAll(&e, p, original, e.dur())
	touch(&e, now)
	return []Event{e}, nil
}

// applyAll applies a patch to a whole event. The time a person set on the occurrence they edited moves the event's start by the same amount.
func applyAll(e *Event, p Patch, original time.Time, d time.Duration) {
	p.apply(e)
	if p.Start != nil {
		shift := p.Start.Sub(original)
		if e.Rule != "" && p.Rule == nil {
			e.Rule = shiftRule(e.Rule, *p.Start, original, e.loc())
		}
		e.Start = e.Start.Add(shift)
		e.End = e.Start.Add(d)
		for i := range e.Skips {
			e.Skips[i] = e.Skips[i].Add(shift)
		}
		for i := range e.Changes {
			e.Changes[i].Original = e.Changes[i].Original.Add(shift)
		}
	}
	if p.End != nil && p.Start == nil {
		e.End = *p.End
	} else if p.End != nil {
		e.End = e.Start.Add(p.End.Sub(*p.Start))
	}
	if p.Rule != nil {
		e.Rule = strings.TrimPrefix(*p.Rule, "RRULE:")
		if e.Rule == "" {
			e.Skips, e.Changes = nil, nil
		}
	}
}

// rebaseCount lowers a COUNT by the repeats already used before a split, so "10 times" still means 10 in all.
func rebaseCount(rule string, used int) string {
	parts := strings.Split(strings.TrimPrefix(rule, "RRULE:"), ";")
	for i, p := range parts {
		if strings.HasPrefix(p, "COUNT=") {
			n := 0
			for _, c := range p[6:] {
				n = n*10 + int(c-'0')
			}
			if n -= used; n < 1 {
				n = 1
			}
			parts[i] = "COUNT=" + itoa(n)
		}
	}
	return strings.Join(parts, ";")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// Between expands many events into one list, soonest first, leaving out an event whose rule cannot be read rather than failing the lot.
func Between(events []Event, from, to time.Time) []Occurrence {
	var out []Occurrence
	for i := range events {
		os, err := events[i].Expand(from, to)
		if err != nil {
			continue
		}
		out = append(out, os...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out
}

// Reminder is one reminder that comes due: the occurrence it is for, when it fires, and how many minutes before the start it was set for.
type Reminder struct {
	Key    string    `json:"key"`
	Title  string    `json:"title"`
	At     time.Time `json:"at"`
	Start  time.Time `json:"start"`
	Mins   int       `json:"mins"`
	AllDay bool      `json:"allDay,omitempty"`
}

// DueReminders lists the reminders that fire in [from, to), soonest first. A reminder belongs to an occurrence, so a repeating event reminds
// before each of its days.
func DueReminders(events []Event, from, to time.Time) []Reminder {
	var out []Reminder
	for _, o := range Between(events, from, to.Add(7*24*time.Hour)) {
		for _, m := range o.Reminders {
			at := o.Start.Add(-time.Duration(m) * time.Minute)
			if !at.Before(from) && at.Before(to) {
				out = append(out, Reminder{Key: o.Key, Title: o.Title, At: at, Start: o.Start, Mins: m, AllDay: o.AllDay})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

var dayCodes = []string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// shiftRule keeps a repeat on the days its event was moved to: a weekly event moved from Tuesday to Wednesday repeats on Wednesdays, a monthly
// one moved to the 12th repeats on the 12th, and one kept on "the second Tuesday" is kept on the new day's place in its month. A rule with
// none of these (daily, yearly, an interval only) already follows the start.
func shiftRule(rule string, to, from time.Time, loc *time.Location) string {
	toL, fromL := to.In(loc), from.In(loc)
	days := int(time.Date(toL.Year(), toL.Month(), toL.Day(), 0, 0, 0, 0, time.UTC).Sub(time.Date(fromL.Year(), fromL.Month(), fromL.Day(), 0, 0, 0, 0, time.UTC)) / (24 * time.Hour))
	if days == 0 {
		return rule
	}
	parts := strings.Split(strings.TrimPrefix(rule, "RRULE:"), ";")
	monthly := false
	for _, p := range parts {
		if p == "FREQ=MONTHLY" {
			monthly = true
		}
	}
	for i, p := range parts {
		switch {
		case strings.HasPrefix(p, "BYMONTHDAY=") && monthly:
			parts[i] = "BYMONTHDAY=" + itoa(toL.Day())
		case strings.HasPrefix(p, "BYDAY="):
			var out []string
			for _, d := range strings.Split(p[6:], ",") {
				n := 0
				code := d
				if len(d) > 2 {
					code = d[len(d)-2:]
					if monthly {
						n = (toL.Day()-1)/7 + 1
						if toL.AddDate(0, 0, 7).Month() != toL.Month() {
							n = -1
						}
						out = append(out, signed(n)+dayCodes[toL.Weekday()])
						continue
					}
				}
				at := 0
				for j, c := range dayCodes {
					if c == code {
						at = j
					}
				}
				out = append(out, dayCodes[((at+days)%7+7)%7])
			}
			parts[i] = "BYDAY=" + strings.Join(out, ",")
		}
	}
	return strings.Join(parts, ";")
}

func signed(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	return itoa(n)
}
