package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/patrickryan01/halyard/internal/engine"
	"github.com/patrickryan01/halyard/internal/localcal"
)

const remindedKey = "cal_reminded"

// StartReminders raises a reminder for every event on every calendar, whether it lives on this computer or came from a server. The desktop
// notification path is the one new mail uses. Each reminder of each occurrence fires once: the ones already raised are kept in the settings,
// so a restart, a second sync of the same event, or a calendar that holds the event twice never rings it twice. A reminder missed while the
// computer slept rings when it wakes, up to ten minutes late; older ones are dropped.
func (s *Server) StartReminders(ctx context.Context) {
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		last := time.Now().Add(-10 * time.Minute)
		for {
			now := time.Now()
			s.raiseReminders(last, now)
			last = now
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// upcomingReminders lists the reminders of every shown calendar that fire in [from, to), soonest first.
func (s *Server) upcomingReminders(from, to time.Time) ([]localcal.Reminder, error) {
	cs, err := s.Eng.St.Calendars()
	if err != nil {
		return nil, err
	}
	var shown []string
	for _, c := range cs {
		if c.Source != "holiday" && !c.Hidden {
			shown = append(shown, c.ID)
		}
	}
	if len(shown) == 0 {
		return []localcal.Reminder{}, nil
	}
	evs, err := s.Eng.St.CalendarEvents(false, shown...)
	if err != nil {
		return nil, err
	}
	due := localcal.DueReminders(evs, from, to)
	if due == nil {
		due = []localcal.Reminder{}
	}
	return due, nil
}

// reminderRoutes serves the phone: the reminders that fall in a window, so the app can hand each one to the system's exact alarm clock. The
// desktop raises its own from the tick above.
func (s *Server) reminderRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/cal/reminders", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		from, err1 := time.Parse(time.RFC3339, q("from"))
		to, err2 := time.Parse(time.RFC3339, q("to"))
		if err1 != nil || err2 != nil || !to.After(from) || to.Sub(from) > 7*24*time.Hour {
			return nil, errors.New("Choose a start and an end, at most a week apart.")
		}
		return s.upcomingReminders(from, to)
	}))
}

func (s *Server) raiseReminders(from, to time.Time) {
	due, err := s.upcomingReminders(from, to)
	if err != nil || len(due) == 0 {
		return
	}
	done := map[string]int64{}
	_ = json.Unmarshal([]byte(s.Eng.St.Setting(remindedKey, "{}")), &done)
	for k, at := range done {
		if time.Unix(at, 0).Before(to.Add(-48 * time.Hour)) {
			delete(done, k)
		}
	}
	// the same title at the same moment is one reminder, however many calendars hold a copy
	for _, r := range due {
		k := fmt.Sprintf("%s|%d", r.Key, r.Mins)
		k2 := fmt.Sprintf("%s|%d|%d", r.Title, r.Start.Unix(), r.Mins)
		if done[k] != 0 || done[k2] != 0 {
			continue
		}
		done[k], done[k2] = r.At.Unix(), r.At.Unix()
		// the time is told in the person's own zone: Hearth's zone when Hearth is connected, this computer's otherwise
		body := "Starts at " + r.Start.In(s.calendarLocation()).Format("15:04")
		if r.AllDay {
			body = "Today"
		} else if r.Mins == 0 {
			body = "Starting now"
		}
		s.Eng.Emit(engine.Event{Type: "reminder", ID: r.Key, From: r.Title, Subject: body})
	}
	b, _ := json.Marshal(done)
	_ = s.Eng.St.SetSetting(remindedKey, string(b))
}
