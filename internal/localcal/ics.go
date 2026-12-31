package localcal

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	stampUTC  = "20060102T150405Z"
	stampDate = "20060102"
	stampLoc  = "20060102T150405"
)

func esc(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "\n", `\n`, ",", `\,`, ";", `\;`)
	return r.Replace(strings.ReplaceAll(s, "\r", ""))
}

func unesc(s string) string {
	return strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\\`, `\`).Replace(s)
}

// fold breaks a content line at 75 octets, on a character boundary, the way RFC 5545 asks.
func fold(l string) string {
	if len(l) <= 75 {
		return l
	}
	var b strings.Builder
	n := 0
	for _, r := range l {
		w := len(string(r))
		if n+w > 75 {
			b.WriteString("\r\n ")
			n = 1
		}
		b.WriteRune(r)
		n += w
	}
	return b.String()
}

func put(b *strings.Builder, l string) { b.WriteString(fold(l)); b.WriteString("\r\n") }

func dt(name string, t time.Time, allDay bool, loc *time.Location) string {
	switch {
	case allDay:
		return name + ";VALUE=DATE:" + t.UTC().Format(stampDate)
	case loc != time.UTC:
		return name + ";TZID=" + loc.String() + ":" + t.In(loc).Format(stampLoc)
	}
	return name + ":" + t.UTC().Format(stampUTC)
}

// ICS writes events as one iCalendar file: a VEVENT for each event, a VEVENT with RECURRENCE-ID for each changed repeat, EXDATE for each
// removed one, a VALARM for each reminder. An archived event is left out.
func ICS(name string, events []Event) string {
	var b strings.Builder
	put(&b, "BEGIN:VCALENDAR")
	put(&b, "VERSION:2.0")
	put(&b, "PRODID:-//Halyard//Calendar//EN")
	put(&b, "CALSCALE:GREGORIAN")
	if name != "" {
		put(&b, "X-WR-CALNAME:"+esc(name))
	}
	for i := range events {
		e := &events[i]
		if e.Removed != nil {
			continue
		}
		loc := e.loc()
		vevent(&b, e, e.Title, e.Notes, e.Place, e.Start, e.End, "", loc)
		for _, c := range e.Changes {
			vevent(&b, e, c.Title, c.Notes, c.Place, c.Start, c.End, dt("RECURRENCE-ID", c.Original, e.AllDay, loc), loc)
		}
	}
	put(&b, "END:VCALENDAR")
	return b.String()
}

func vevent(b *strings.Builder, e *Event, title, notes, place string, start, end time.Time, recID string, loc *time.Location) {
	put(b, "BEGIN:VEVENT")
	put(b, "UID:"+e.ID)
	put(b, "DTSTAMP:"+e.Updated.UTC().Format(stampUTC))
	if recID != "" {
		put(b, recID)
	}
	put(b, dt("DTSTART", start, e.AllDay, loc))
	if end.After(start) {
		put(b, dt("DTEND", end, e.AllDay, loc))
	}
	put(b, "SUMMARY:"+esc(title))
	if notes != "" {
		put(b, "DESCRIPTION:"+esc(notes))
	}
	if place != "" {
		put(b, "LOCATION:"+esc(place))
	}
	if e.Sequence > 0 {
		put(b, "SEQUENCE:"+strconv.Itoa(e.Sequence))
	}
	if recID == "" {
		if e.Rule != "" {
			put(b, "RRULE:"+e.Rule)
		}
		for _, s := range e.Skips {
			put(b, dt("EXDATE", s, e.AllDay, loc))
		}
	}
	if e.Organizer != "" {
		put(b, "ORGANIZER:mailto:"+e.Organizer)
	}
	for _, a := range e.Attendees {
		p := "ATTENDEE;PARTSTAT=" + partstat(a.Response)
		if a.Name != "" {
			p += `;CN="` + strings.ReplaceAll(a.Name, `"`, "") + `"`
		}
		put(b, p+":mailto:"+a.Email)
	}
	for _, m := range e.Reminders {
		put(b, "BEGIN:VALARM")
		put(b, "ACTION:DISPLAY")
		put(b, "DESCRIPTION:"+esc(title))
		put(b, "TRIGGER:-PT"+strconv.Itoa(m)+"M")
		put(b, "END:VALARM")
	}
	put(b, "END:VEVENT")
}

func partstat(r string) string {
	switch r {
	case "yes":
		return "ACCEPTED"
	case "no":
		return "DECLINED"
	case "maybe":
		return "TENTATIVE"
	}
	return "NEEDS-ACTION"
}

func response(p string) string {
	switch strings.ToUpper(p) {
	case "ACCEPTED":
		return "yes"
	case "DECLINED":
		return "no"
	case "TENTATIVE":
		return "maybe"
	}
	return "needs"
}

type line struct {
	name   string
	params map[string]string
	value  string
}

func unfold(s string) []string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if len(l) > 0 && (l[0] == ' ' || l[0] == '\t') && len(out) > 0 {
			out[len(out)-1] += l[1:]
			continue
		}
		out = append(out, l)
	}
	return out
}

func parseLine(l string) (line, bool) {
	inq, ci := false, -1
	for i, r := range l {
		if r == '"' {
			inq = !inq
		}
		if r == ':' && !inq {
			ci = i
			break
		}
	}
	if ci < 0 {
		return line{}, false
	}
	head := l[:ci]
	var parts []string
	inq, start := false, 0
	for i, r := range head {
		if r == '"' {
			inq = !inq
		}
		if r == ';' && !inq {
			parts = append(parts, head[start:i])
			start = i + 1
		}
	}
	parts = append(parts, head[start:])
	p := line{name: strings.ToUpper(parts[0]), params: map[string]string{}, value: l[ci+1:]}
	for _, kv := range parts[1:] {
		if i := strings.Index(kv, "="); i > 0 {
			p.params[strings.ToUpper(kv[:i])] = strings.Trim(kv[i+1:], `"`)
		}
	}
	return p, true
}

// when reads a DTSTART-like line: the instant, whether it is a date, and the zone it was written in.
func when(p line, dflt *time.Location) (time.Time, bool, string) {
	v := strings.TrimSpace(p.value)
	loc := dflt
	zone := ""
	if tz := p.params["TZID"]; tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			loc, zone = l, tz
		}
	}
	if p.params["VALUE"] == "DATE" || len(v) == 8 {
		t, err := time.ParseInLocation(stampDate, v, time.UTC)
		if err != nil {
			return time.Time{}, true, ""
		}
		return t, true, ""
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.Parse(stampUTC, v)
		if err != nil {
			return time.Time{}, false, ""
		}
		return t, false, "UTC"
	}
	t, err := time.ParseInLocation(stampLoc, v, loc)
	if err != nil {
		return time.Time{}, false, ""
	}
	return t, false, zone
}

// ParseICS reads every event in an iCalendar file into calendar cal. A changed repeat (RECURRENCE-ID) is folded into its series. A file that
// holds no event is an error, so an import that read nothing says so. Floating times are read in loc.
func ParseICS(text, cal string, loc *time.Location, now time.Time) ([]Event, error) {
	if loc == nil {
		loc = time.Local
	}
	lines := unfold(text)
	type raw struct {
		e     Event
		recID time.Time
		isRec bool
	}
	var all []raw
	var cur *raw
	alarm := false
	for _, l := range lines {
		p, ok := parseLine(l)
		if !ok {
			continue
		}
		switch {
		case p.name == "BEGIN" && strings.EqualFold(p.value, "VEVENT"):
			cur = &raw{e: Event{Calendar: cal, Updated: now}}
		case p.name == "END" && strings.EqualFold(p.value, "VEVENT"):
			if cur != nil && !cur.e.Start.IsZero() {
				if cur.e.ID == "" {
					cur.e.ID = NewID()
				}
				if !cur.e.End.After(cur.e.Start) && cur.e.AllDay {
					cur.e.End = cur.e.Start.Add(24 * time.Hour)
				}
				all = append(all, *cur)
			}
			cur = nil
		case cur == nil:
		case p.name == "BEGIN" && strings.EqualFold(p.value, "VALARM"):
			alarm = true
		case p.name == "END" && strings.EqualFold(p.value, "VALARM"):
			alarm = false
		case alarm:
			if p.name == "TRIGGER" {
				if m, ok := triggerMinutes(p.value); ok {
					cur.e.Reminders = append(cur.e.Reminders, m)
				}
			}
		default:
			e := &cur.e
			switch p.name {
			case "UID":
				e.ID = strings.TrimSpace(p.value)
			case "SUMMARY":
				e.Title = unesc(p.value)
			case "DESCRIPTION":
				e.Notes = unesc(p.value)
			case "LOCATION":
				e.Place = unesc(p.value)
			case "SEQUENCE":
				e.Sequence, _ = strconv.Atoi(strings.TrimSpace(p.value))
			case "DTSTART":
				t, d, z := when(p, loc)
				e.Start, e.AllDay = t, d
				if z != "" && z != "UTC" {
					e.TZ = z
				}
			case "DTEND":
				t, _, _ := when(p, loc)
				e.End = t
			case "DURATION":
				if d, ok := parseDur(p.value); ok {
					e.End = e.Start.Add(d)
				}
			case "RRULE":
				e.Rule = strings.TrimSpace(p.value)
			case "EXDATE":
				for _, v := range strings.Split(p.value, ",") {
					q := p
					q.value = v
					if t, _, _ := when(q, loc); !t.IsZero() {
						e.Skips = append(e.Skips, t)
					}
				}
			case "RECURRENCE-ID":
				t, _, _ := when(p, loc)
				cur.recID, cur.isRec = t, true
			case "ORGANIZER":
				e.Organizer = strings.TrimPrefix(strings.TrimPrefix(p.value, "mailto:"), "MAILTO:")
			case "ATTENDEE":
				e.Attendees = append(e.Attendees, Attendee{Name: p.params["CN"], Email: strings.TrimPrefix(strings.TrimPrefix(p.value, "mailto:"), "MAILTO:"), Response: response(p.params["PARTSTAT"])})
			}
		}
	}
	var out []Event
	index := map[string]int{}
	for _, r := range all {
		if r.isRec {
			continue
		}
		if r.e.TZ == "" && !r.e.AllDay && r.e.Rule != "" {
			r.e.TZ = loc.String()
		}
		index[r.e.ID] = len(out)
		out = append(out, r.e)
	}
	for _, r := range all {
		if !r.isRec {
			continue
		}
		i, ok := index[r.e.ID]
		if !ok {
			// a changed repeat whose series is not in the file stands on its own
			out = append(out, r.e)
			continue
		}
		out[i].Changes = append(out[i].Changes, Change{Original: r.recID, Title: r.e.Title, Notes: r.e.Notes, Place: r.e.Place, Start: r.e.Start, End: r.e.End})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("calendar: that file holds no events")
	}
	return out, nil
}

// triggerMinutes reads a trigger such as -PT15M, -PT1H or -P1D as minutes before the start.
func triggerMinutes(v string) (int, bool) {
	v = strings.TrimSpace(v)
	neg := strings.HasPrefix(v, "-")
	d, ok := parseDur(strings.TrimPrefix(strings.TrimPrefix(v, "-"), "+"))
	if !ok || !neg {
		return 0, false
	}
	return int(d / time.Minute), true
}

func parseDur(v string) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "P") {
		return 0, false
	}
	v = v[1:]
	var d time.Duration
	num := 0
	inTime := false
	seen := false
	for _, c := range v {
		switch {
		case c == 'T':
			inTime = true
		case c >= '0' && c <= '9':
			num = num*10 + int(c-'0')
			seen = true
		case c == 'W':
			d += time.Duration(num) * 7 * 24 * time.Hour
			num = 0
		case c == 'D':
			d += time.Duration(num) * 24 * time.Hour
			num = 0
		case c == 'H' && inTime:
			d += time.Duration(num) * time.Hour
			num = 0
		case c == 'M' && inTime:
			d += time.Duration(num) * time.Minute
			num = 0
		case c == 'S' && inTime:
			d += time.Duration(num) * time.Second
			num = 0
		default:
			return 0, false
		}
	}
	return d, seen
}

// ICSInvite is one event as a message about it (iTIP, RFC 5546): METHOD:REQUEST asks guests to come or tells them what changed, and
// METHOD:CANCEL tells them it is off. The organizer is the sender; every guest is asked for an answer.
func ICSInvite(method string, e Event) string {
	e.Changes = nil
	if method == "CANCEL" {
		e.Reminders = nil
	}
	text := ICS("", []Event{e})
	text = strings.Replace(text, "VERSION:2.0\r\n", "VERSION:2.0\r\nMETHOD:"+method+"\r\n", 1)
	text = strings.Replace(text, "ATTENDEE;PARTSTAT=NEEDS-ACTION", "ATTENDEE;ROLE=REQ-PARTICIPANT;RSVP=TRUE;PARTSTAT=NEEDS-ACTION", -1)
	if method == "CANCEL" {
		text = strings.Replace(text, "SUMMARY:", "STATUS:CANCELLED\r\nSUMMARY:", 1)
	}
	return text
}
