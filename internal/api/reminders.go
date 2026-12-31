package api

import (
	"context"
	"encoding/json"
	"fmt"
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

func (s *Server) raiseReminders(from, to time.Time) {
	cs, err := s.Eng.St.Calendars()
	if err != nil {
		return
	}
	var shown []string
	for _, c := range cs {
		if c.Source != "holiday" && !c.Hidden {
			shown = append(shown, c.ID)
		}
	}
	if len(shown) == 0 {
		return
	}
	evs, err := s.Eng.St.CalendarEvents(false, shown...)
	if err != nil {
		return
	}
	due := localcal.DueReminders(evs, from, to)
	if len(due) == 0 {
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
		body := "Starts at " + r.Start.Local().Format("15:04")
		if r.Mins == 0 {
			body = "Starting now"
		}
		s.Eng.Emit(engine.Event{Type: "reminder", ID: r.Key, From: r.Title, Subject: body})
	}
	b, _ := json.Marshal(done)
	_ = s.Eng.St.SetSetting(remindedKey, string(b))
}
