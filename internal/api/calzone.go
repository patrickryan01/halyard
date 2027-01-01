package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/hearthfiles"
)

const (
	zoneKey       = "calendarZone"       // the zone Hearth keeps for the person, shown as the calendar's own
	zoneSourceKey = "calendarZoneSource" // device, chosen or empty
	deviceZoneKey = "deviceZone"         // the zone this computer or phone reports
)

// realZone says whether name is a zone worth sending or showing: a known IANA name that is not plain UTC.
func realZone(name string) bool {
	name = strings.TrimSpace(name)
	switch name {
	case "", "UTC", "Etc/UTC", "Etc/GMT", "GMT", "Local":
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// hearthZoneName is the person's zone from Hearth, and only while Hearth is connected: disconnecting leaves nothing of it behind.
func (s *Server) hearthZoneName() string {
	if s.Eng.St.Setting(hearthURLKey, "") == "" {
		return ""
	}
	if z := s.Eng.St.Setting(zoneKey, ""); realZone(z) {
		return z
	}
	return ""
}

// zoneName is the zone to show the calendar in, as an IANA name, or "" when there is none to name. It is the person's zone from Hearth when
// Hearth is connected and keeps one, else the zone the window or phone reported for this computer. It is never Go's "Local", which is not a
// name a browser or a phone knows; the window takes "" as its own zone.
func (s *Server) zoneName() string {
	if z := s.hearthZoneName(); z != "" {
		return z
	}
	if d := s.Eng.St.Setting(deviceZoneKey, ""); realZone(d) {
		return d
	}
	return ""
}

// calendarLocation is the zone reminder text is told in: the name above, and this computer's zone when there is no name.
func (s *Server) calendarLocation() *time.Location {
	if z := s.zoneName(); z != "" {
		if loc, err := time.LoadLocation(z); err == nil {
			return loc
		}
	}
	return time.Local
}

// syncZone reads the person's zone from Hearth, telling Hearth this device's zone first when it has none. An older Hearth has no zone, and
// then the calendar keeps this computer's zone.
func (s *Server) syncZone(ctx context.Context, c *hearthfiles.Client) {
	z, err := c.Zone(ctx)
	if errors.Is(err, hearthfiles.ErrNotFound) {
		_ = s.Eng.St.SetSetting(zoneKey, "")
		_ = s.Eng.St.SetSetting(zoneSourceKey, "")
		return
	}
	if err != nil {
		return // unreachable: keep the zone from the last time
	}
	if dev := s.Eng.St.Setting(deviceZoneKey, ""); !z.Set && realZone(dev) {
		if c.ReportZone(ctx, dev) == nil {
			if again, err := c.Zone(ctx); err == nil {
				z = again
			}
		}
	}
	if realZone(z.Zone) {
		_ = s.Eng.St.SetSetting(zoneKey, z.Zone)
		_ = s.Eng.St.SetSetting(zoneSourceKey, z.Source)
	}
}

func (s *Server) zoneRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	// the window or the phone says which zone its device is in; the core passes it to Hearth when the person has no zone there yet
	h("POST /api/cal/zone", call(s, func(ctx context.Context, in struct {
		Device string `json:"device"`
	}) (any, error) {
		if realZone(in.Device) {
			if err := s.Eng.St.SetSetting(deviceZoneKey, strings.TrimSpace(in.Device)); err != nil {
				return nil, err
			}
			if c, err := s.hearth(); err == nil {
				s.syncZone(ctx, c)
			}
		}
		return s.zoneState(), nil
	}))
}

func (s *Server) zoneState() map[string]any {
	from := s.hearthZoneName() != ""
	src := ""
	if from {
		src = s.Eng.St.Setting(zoneSourceKey, "")
	}
	return map[string]any{"zone": s.zoneName(), "source": src, "fromHearth": from}
}

// forgetZone drops the zone Hearth kept, when Hearth is disconnected.
func (s *Server) forgetZone() {
	_ = s.Eng.St.SetSetting(zoneKey, "")
	_ = s.Eng.St.SetSetting(zoneSourceKey, "")
}
