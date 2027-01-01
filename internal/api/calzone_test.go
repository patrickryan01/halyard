package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeHearth answers /app/zone the way Hearth does: a zone from the device is kept only while the person has none, and one they chose stays.
type fakeHearth struct {
	mu      sync.Mutex
	zone    string
	source  string
	set     bool
	reports []string
	old     bool // an older Hearth with no /app/zone
}

func (f *fakeHearth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path != "/app/zone" || f.old {
		http.NotFound(w, r)
		return
	}
	if r.Header.Get("Authorization") != "Bearer tok" {
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	if r.Method == "POST" {
		var in struct{ Zone, Source string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.reports = append(f.reports, in.Zone)
		if !f.set && in.Zone != "UTC" && in.Zone != "Etc/UTC" {
			f.zone, f.source, f.set = in.Zone, in.Source, true
		}
		w.WriteHeader(204)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"zone": f.zone, "source": f.source, "set": f.set, "company": "America/New_York"})
}

func connectFake(t *testing.T, s *Server, f *fakeHearth) {
	t.Helper()
	ts := httptest.NewServer(f)
	t.Cleanup(ts.Close)
	if err := s.Eng.St.SetSetting(hearthURLKey, ts.URL); err != nil {
		t.Fatal(err)
	}
	if err := s.Eng.Sec.Put(hearthTokenKey, []byte("tok")); err != nil {
		t.Fatal(err)
	}
}

// The window tells the core which zone the device is in; the core passes it to Hearth once, never for UTC, never over a zone the person
// chose, and then the calendar is shown in the zone Hearth keeps.
func TestCalendarZoneFollowsHearth(t *testing.T) {
	s, _ := newServer(t)
	f := &fakeHearth{}
	connectFake(t, s, f)

	// UTC is never reported
	calDo(t, s, "POST", "/api/cal/zone", `{"device":"UTC"}`)
	if len(f.reports) != 0 {
		t.Fatalf("UTC must not be sent: %v", f.reports)
	}
	// a real device zone is reported once and Hearth keeps it
	code, b := calDo(t, s, "POST", "/api/cal/zone", `{"device":"America/Mexico_City"}`)
	if code != 200 || !strings.Contains(string(b), `"zone":"America/Mexico_City"`) {
		t.Fatalf("zone after the report: %d %s", code, b)
	}
	if len(f.reports) != 1 || f.reports[0] != "America/Mexico_City" {
		t.Fatalf("reports: %v", f.reports)
	}
	// the state the calendar reads carries it
	_, b = calDo(t, s, "GET", "/api/cal/state", "")
	if !strings.Contains(string(b), `"zone":{"fromHearth":true,"source":"device","zone":"America/Mexico_City"}`) {
		t.Fatalf("state: %s", b)
	}
	// the person picks another zone in Hearth: a device report never replaces it, and the calendar follows the choice on the next sync
	f.mu.Lock()
	f.zone, f.source = "Europe/Madrid", "chosen"
	f.mu.Unlock()
	calDo(t, s, "POST", "/api/cal/zone", `{"device":"Asia/Tokyo"}`)
	if len(f.reports) != 1 {
		t.Fatalf("a zone the person chose must not be reported over: %v", f.reports)
	}
	if loc := s.calendarLocation().String(); loc != "Europe/Madrid" {
		t.Fatalf("the calendar shows %s, want Europe/Madrid", loc)
	}
}

// An older Hearth has no zone: the calendar keeps this computer's zone and nothing breaks.
func TestCalendarZoneOlderHearth(t *testing.T) {
	s, _ := newServer(t)
	connectFake(t, s, &fakeHearth{old: true})
	_ = s.Eng.St.SetSetting(zoneKey, "America/Chicago") // left from an earlier, newer Hearth
	code, b := calDo(t, s, "POST", "/api/cal/zone", `{"device":"America/Denver"}`)
	if code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	if s.Eng.St.Setting(zoneKey, "") != "" || strings.Contains(string(b), `"fromHearth":true`) {
		t.Fatalf("an older Hearth must clear the Hearth zone: %s", b)
	}
}

func TestRealZone(t *testing.T) {
	for _, n := range []string{"", "UTC", "Etc/UTC", "Local", "Not/AZone"} {
		if realZone(n) {
			t.Fatalf("%q must not count as a zone", n)
		}
	}
	if !realZone("America/New_York") || !realZone("Asia/Kolkata") {
		t.Fatal("a real zone must count")
	}
}

// With no Hearth the calendar must never be told Go's own name for this computer's zone. On a normal machine (an /etc/localtime, or Windows)
// time.Local is named "Local", which no browser or phone knows: the window threw on it and showed an error with no events. The answer is the
// zone the window reported when it is a real one, and an empty string otherwise.
func TestCalendarStateWithoutHearthNeverNamesLocal(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("Local", -8*3600)
	t.Cleanup(func() { time.Local = old })
	s, _ := newServer(t)

	_, b := calDo(t, s, "GET", "/api/cal/state", "")
	if strings.Contains(string(b), "Local") {
		t.Fatalf("the state names the zone Local: %s", b)
	}
	if !strings.Contains(string(b), `"zone":{"fromHearth":false,"source":"","zone":""}`) {
		t.Fatalf("with no Hearth and no reported zone the zone is empty: %s", b)
	}
	// a reported zone is the calendar's zone; UTC and nonsense are not
	calDo(t, s, "POST", "/api/cal/zone", `{"device":"Local"}`)
	calDo(t, s, "POST", "/api/cal/zone", `{"device":"UTC"}`)
	_, b = calDo(t, s, "GET", "/api/cal/state", "")
	if !strings.Contains(string(b), `"zone":""`) {
		t.Fatalf("Local and UTC are not zones to report: %s", b)
	}
	calDo(t, s, "POST", "/api/cal/zone", `{"device":"America/Denver"}`)
	_, b = calDo(t, s, "GET", "/api/cal/state", "")
	if !strings.Contains(string(b), `"zone":{"fromHearth":false,"source":"","zone":"America/Denver"}`) {
		t.Fatalf("the reported zone is the calendar's zone: %s", b)
	}
	// reminders are told in this computer's zone when there is nothing to name
	if s.calendarLocation().String() != "America/Denver" {
		t.Fatalf("reminder zone: %s", s.calendarLocation())
	}
}

// Disconnecting Hearth takes its zone with it: the calendar goes back to this computer's zone.
func TestCalendarZoneGoesWithHearth(t *testing.T) {
	s, _ := newServer(t)
	f := &fakeHearth{}
	connectFake(t, s, f)
	calDo(t, s, "POST", "/api/cal/zone", `{"device":"Asia/Kolkata"}`)
	f.mu.Lock()
	f.zone, f.source = "Europe/Madrid", "chosen"
	f.mu.Unlock()
	calDo(t, s, "POST", "/api/cal/zone", `{"device":"America/Denver"}`)
	_, b := calDo(t, s, "GET", "/api/cal/state", "")
	if !strings.Contains(string(b), `"zone":{"fromHearth":true,"source":"chosen","zone":"Europe/Madrid"}`) {
		t.Fatalf("connected: %s", b)
	}
	if code, b := calDo(t, s, "POST", "/api/hearth/disconnect", `{}`); code != 200 {
		t.Fatalf("disconnect: %d %s", code, b)
	}
	_, b = calDo(t, s, "GET", "/api/cal/state", "")
	if strings.Contains(string(b), "Europe/Madrid") || !strings.Contains(string(b), `"zone":{"fromHearth":false,"source":"","zone":"America/Denver"}`) {
		t.Fatalf("after disconnect the calendar must be in this computer's zone: %s", b)
	}
	if s.Eng.St.Setting(zoneKey, "") != "" {
		t.Fatal("the Hearth zone must be forgotten on disconnect")
	}
}
