package store

import (
	"encoding/json"

	"github.com/patrickryan01/halyard/internal/localcal"
)

// Calendar is one calendar on this computer, or a mirror of one a server holds.
type Calendar struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Source string `json:"source"`           // local, hearth or dav
	Remote string `json:"remote,omitempty"` // where a server holds it
	Hidden bool   `json:"hidden,omitempty"` // unticked in the list
	Gone   bool   `json:"gone,omitempty"`   // taken off the list; its events stay, archived
	Sync   string `json:"sync,omitempty"`   // the server's change tag at the last sync
}

// Calendars lists every calendar that is not taken off the list.
func (s *Store) Calendars() ([]Calendar, error) {
	rows, err := s.db.Query(`SELECT data FROM cal_calendars ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Calendar
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		var c Calendar
		if json.Unmarshal([]byte(d), &c) == nil && !c.Gone {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

// PutCalendar adds or changes a calendar.
func (s *Store) PutCalendar(c Calendar) error {
	b, _ := json.Marshal(c)
	_, err := s.db.Exec(`INSERT INTO cal_calendars(id,data) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data`, c.ID, string(b))
	return err
}

// CalendarEvents returns every event of the given calendars (all of them when none are named), archived ones too when withRemoved.
func (s *Store) CalendarEvents(withRemoved bool, calendars ...string) ([]localcal.Event, error) {
	q := `SELECT data FROM cal_events`
	var args []any
	var where []string
	if !withRemoved {
		where = append(where, `removed=0`)
	}
	if len(calendars) > 0 {
		in := ""
		for i, c := range calendars {
			if i > 0 {
				in += ","
			}
			in += "?"
			args = append(args, c)
		}
		where = append(where, `calendar_id IN (`+in+`)`)
	}
	for i, w := range where {
		if i == 0 {
			q += ` WHERE ` + w
		} else {
			q += ` AND ` + w
		}
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []localcal.Event
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		var e localcal.Event
		if json.Unmarshal([]byte(d), &e) == nil {
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

// CalendarEvent returns one event by id, archived or not.
func (s *Store) CalendarEvent(id string) (localcal.Event, bool) {
	var d string
	if err := s.db.QueryRow(`SELECT data FROM cal_events WHERE id=?`, id).Scan(&d); err != nil {
		return localcal.Event{}, false
	}
	var e localcal.Event
	if json.Unmarshal([]byte(d), &e) != nil {
		return localcal.Event{}, false
	}
	return e, true
}

// PutCalendarEvents saves events in one step: all of them or none, so a split of a repeating event never leaves half of itself behind.
func (s *Store) PutCalendarEvents(es ...localcal.Event) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range es {
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		rm, dirty := 0, 0
		if e.Removed != nil {
			rm = 1
		}
		if e.Dirty {
			dirty = 1
		}
		if _, err := tx.Exec(`INSERT INTO cal_events(id,calendar_id,removed,dirty,data) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET calendar_id=excluded.calendar_id, removed=excluded.removed, dirty=excluded.dirty, data=excluded.data`,
			e.ID, e.Calendar, rm, dirty, string(b)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
