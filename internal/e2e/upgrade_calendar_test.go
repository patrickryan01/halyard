package e2e

// An upgrade keeps what the calendar, Files and Chat added: the person's events (with the repeat that was changed on one day), the folders
// they picked, the setting that hides Chat, and the Hearth connection (the address and the token). It runs the old release's daemon when
// HALYARD_OLD_BINS names one, then the build under test (HALYARD_NEW_BIN) twice on one data folder, and needs no mail lab.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpgradeKeepsCalendarFilesChatAndHearth(t *testing.T) {
	newBin := os.Getenv("HALYARD_NEW_BIN")
	if newBin == "" {
		t.Skip("HALYARD_NEW_BIN not set")
	}
	hearth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/whoami" && r.Header.Get("Authorization") == "Bearer hearth_api_test" {
			_ = json.NewEncoder(w).Encode(map[string]any{"principal_id": "p1", "name": "Sam Rivera", "org_id": "o1"})
			return
		}
		http.NotFound(w, r)
	}))
	defer hearth.Close()
	olds := []string{"current=" + newBin}
	if v := os.Getenv("HALYARD_OLD_BINS"); v != "" {
		olds = strings.Split(v, ",")
	}
	for _, spec := range olds {
		ver, bin, _ := strings.Cut(spec, "=")
		t.Run(ver, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "halyard")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			picked := filepath.Join(t.TempDir(), "Plant files")
			if err := os.MkdirAll(picked, 0o755); err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(picked, "notes.txt"), []byte("keep me"), 0o644)

			old := startDaemon(t, bin, dir)
			if err := old.call("POST", "/api/hearth/connect", map[string]string{"url": hearth.URL, "token": "hearth_api_test"}, nil); err != nil {
				old.stop()
				t.Fatal(err)
			}
			old.stop()

			nd := startDaemon(t, newBin, dir)
			status := func(d *daemon, what string) {
				t.Helper()
				var st struct {
					Connected bool
					URL, Name string
				}
				if err := d.call("GET", "/api/hearth/status", nil, &st); err != nil {
					t.Fatal(err)
				}
				if !st.Connected || st.URL != hearth.URL || st.Name != "Sam Rivera" {
					t.Fatalf("%s: the Hearth connection was lost: %+v", what, st)
				}
			}
			status(nd, "after the upgrade")
			start := time.Date(2027, 3, 2, 9, 0, 0, 0, time.UTC)
			var ev struct{ ID string }
			if err := nd.call("POST", "/api/cal/event/save", map[string]any{"title": "Line 3 standup", "start": start.Format(time.RFC3339), "end": start.Add(30 * time.Minute).Format(time.RFC3339), "tz": "UTC",
				"repeat": map[string]any{"freq": "weekly", "interval": 1, "end": "after", "count": 5}}, &ev); err != nil {
				t.Fatal(err)
			}
			var occ []struct{ Key, Title string }
			q := "/api/cal/events?from=2027-03-01T00:00:00Z&to=2027-05-01T00:00:00Z"
			if err := nd.call("GET", q, nil, &occ); err != nil || len(occ) != 5 {
				t.Fatalf("%v %d", err, len(occ))
			}
			if err := nd.call("POST", "/api/cal/event/save", map[string]any{"key": occ[2].Key, "scope": "this", "title": "Planning", "start": occ[2].Key[strings.LastIndex(occ[2].Key, "#")+1:], "tz": "UTC"}, nil); err != nil {
				// the key carries the original start in compact form; the window sends RFC 3339, so convert
				ts, _ := time.Parse("20060102T150405Z", occ[2].Key[strings.LastIndex(occ[2].Key, "#")+1:])
				if err := nd.call("POST", "/api/cal/event/save", map[string]any{"key": occ[2].Key, "scope": "this", "title": "Planning", "start": ts.Format(time.RFC3339), "tz": "UTC"}, nil); err != nil {
					t.Fatal(err)
				}
			}
			var root struct{ ID string }
			if err := nd.call("POST", "/api/files/roots/add", map[string]string{"path": picked}, &root); err != nil {
				t.Fatal(err)
			}
			if err := nd.call("POST", "/api/settings", map[string]string{"chatHidden": "true"}, nil); err != nil {
				t.Fatal(err)
			}
			nd.stop()

			nd2 := startDaemon(t, newBin, dir)
			defer nd2.stop()
			status(nd2, "after a restart")
			if err := nd2.call("GET", q, nil, &occ); err != nil || len(occ) != 5 || occ[2].Title != "Planning" || occ[1].Title != "Line 3 standup" {
				t.Fatalf("the events or the one changed day were lost: %v %+v", err, occ)
			}
			var roots struct{ Roots []struct{ ID, Path string } }
			if err := nd2.call("GET", "/api/files/roots", nil, &roots); err != nil || len(roots.Roots) != 1 || roots.Roots[0].ID != root.ID {
				t.Fatalf("the picked folder was lost: %v %+v", err, roots)
			}
			var es []struct{ Name string }
			if err := nd2.call("GET", "/api/files/list?root="+root.ID+"&path=", nil, &es); err != nil || len(es) != 1 || es[0].Name != "notes.txt" {
				t.Fatalf("%v %+v", err, es)
			}
			var stt struct{ Settings map[string]string }
			if err := nd2.call("GET", "/api/state", nil, &stt); err != nil || stt.Settings["chatHidden"] != "true" {
				t.Fatalf("hiding Chat was not kept: %v %v", err, stt.Settings["chatHidden"])
			}
			t.Logf("RESULT %s: events, the changed day, the picked folder, Chat hidden and the Hearth connection kept through an upgrade and a restart", ver)
		})
	}
}
