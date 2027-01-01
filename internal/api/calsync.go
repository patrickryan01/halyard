package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/patrickryan01/halyard/internal/calsync"
	"github.com/patrickryan01/halyard/internal/dav"
	"github.com/patrickryan01/halyard/internal/engine"
)

type calSyncState struct {
	mu   sync.Mutex
	last time.Time
	msg  string
	res  calsync.Result
	run  sync.Mutex // one run at a time
	kick chan struct{}
}

var calState = &calSyncState{kick: make(chan struct{}, 1)}

// syncCalendars brings every server calendar in step: Hearth when connected, and each account with a calendar server set.
func (s *Server) syncCalendars(ctx context.Context) {
	calState.run.Lock()
	defer calState.run.Unlock()
	var total calsync.Result
	var errs []string
	add := func(r calsync.Result, err error) {
		total.Pulled += r.Pulled
		total.Pushed += r.Pushed
		total.Archived += r.Archived
		total.Conflicts += r.Conflicts
		total.Failed += r.Failed
		total.Errors = append(total.Errors, r.Errors...)
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	now := time.Now()
	if c, err := s.hearth(); err == nil {
		s.syncZone(ctx, c)
		base := strings.TrimRight(c.Base, "/")
		add(calsync.Run(ctx, s.Eng.St, dav.New(base, "", "", c.Token, false), "hearth", "hearth:", now))
	}
	for id, c := range s.Eng.CalendarServers() {
		add(calsync.Run(ctx, s.Eng.St, c, "dav", id+":", now))
	}
	calState.mu.Lock()
	calState.last, calState.res, calState.msg = now, total, strings.Join(append(errs, total.Errors...), "; ")
	calState.mu.Unlock()
	if total.Pulled+total.Pushed+total.Archived+total.Conflicts > 0 {
		s.Eng.Emit(engine.Event{Type: "calendar"})
	}
}

// StartCalendarSync keeps server calendars in step every minute, and at once after the person changes an event.
func (s *Server) StartCalendarSync(ctx context.Context) {
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			c, cancel := context.WithTimeout(ctx, 3*time.Minute)
			s.syncCalendars(c)
			cancel()
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-calState.kick:
				time.Sleep(800 * time.Millisecond) // a burst of changes is one run
			}
		}
	}()
}

func kickCalendarSync() {
	select {
	case calState.kick <- struct{}{}:
	default:
	}
}

func (s *Server) calSyncRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	s.zoneRoutes(h)
	h("POST /api/cal/sync", call(s, func(ctx context.Context, in struct{}) (any, error) {
		s.syncCalendars(ctx)
		return s.calSyncStatus(), nil
	}))
}

func (s *Server) calSyncStatus() map[string]any {
	calState.mu.Lock()
	defer calState.mu.Unlock()
	return map[string]any{"last": calState.last, "error": calState.msg, "pulled": calState.res.Pulled, "pushed": calState.res.Pushed, "archived": calState.res.Archived, "conflicts": calState.res.Conflicts}
}
