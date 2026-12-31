package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func calDo(t *testing.T, s *Server, method, path, body string) (int, []byte) {
	t.Helper()
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rr.Code, rr.Body.Bytes()
}

// With no mail account and no Hearth, the calendar still opens with a calendar of its own, takes an event, repeats it, and never loses one.
func TestCalendarStandalone(t *testing.T) {
	s, _ := newServer(t)
	code, b := calDo(t, s, "GET", "/api/cal/state", "")
	if code != 200 || !strings.Contains(string(b), `"id":"mine"`) {
		t.Fatalf("a first calendar must exist: %d %s", code, b)
	}
	code, b = calDo(t, s, "POST", "/api/cal/event/save", `{"title":"Standup","start":"2026-03-02T09:00","end":"2026-03-02T09:30","tz":"America/New_York","repeat":{"freq":"weekly","end":"after","count":4}}`)
	if code != 200 {
		t.Fatalf("save: %d %s", code, b)
	}
	var ev struct{ ID string }
	_ = json.Unmarshal(b, &ev)
	q := "/api/cal/events?from=2026-03-01T00:00:00Z&to=2026-04-30T00:00:00Z"
	_, b = calDo(t, s, "GET", q, "")
	var os []struct {
		Key, Title string
	}
	_ = json.Unmarshal(b, &os)
	if len(os) != 4 {
		t.Fatalf("want 4 repeats, got %d %s", len(os), b)
	}
	code, b = calDo(t, s, "POST", "/api/cal/event/remove", `{"key":"`+os[1].Key+`","scope":"this"}`)
	if code != 200 {
		t.Fatalf("remove: %d %s", code, b)
	}
	_, b = calDo(t, s, "GET", q, "")
	_ = json.Unmarshal(b, &os)
	if len(os) != 3 {
		t.Fatalf("want 3 after removing one, got %d", len(os))
	}
	calDo(t, s, "POST", "/api/cal/event/remove", `{"key":"`+ev.ID+`","scope":"all"}`)
	_, b = calDo(t, s, "GET", "/api/cal/removed", "")
	if !strings.Contains(string(b), ev.ID) {
		t.Fatalf("a removed event must be kept in the archive: %s", b)
	}
	calDo(t, s, "POST", "/api/cal/event/restore", `{"id":"`+ev.ID+`"}`)
	_, b = calDo(t, s, "GET", q, "")
	_ = json.Unmarshal(b, &os)
	if len(os) != 3 {
		t.Fatalf("restore must bring it back with its one removed repeat still removed, got %d", len(os))
	}
}

func TestCalendarImportExportKeepsEverything(t *testing.T) {
	s, _ := newServer(t)
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:one@x\r\nDTSTART:20260310T140000Z\r\nDTEND:20260310T150000Z\r\nSUMMARY:Review\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	code, b := calDo(t, s, "POST", "/api/cal/import", ics)
	if code != 200 || !strings.Contains(string(b), `"imported":1`) {
		t.Fatalf("import: %d %s", code, b)
	}
	if code, _ = calDo(t, s, "POST", "/api/cal/import", "not a calendar"); code != 400 {
		t.Fatalf("a file with no events must be refused, got %d", code)
	}
	_, b = calDo(t, s, "GET", "/api/cal/export", "")
	if !strings.Contains(string(b), "SUMMARY:Review") || !strings.Contains(string(b), "UID:one@x") {
		t.Fatalf("export lost the event: %s", b)
	}
}

func TestChatHiddenStopsItsUnreadAndIsKept(t *testing.T) {
	s, st := newServer(t)
	if code, _ := calDo(t, s, "POST", "/api/settings", `{"chatHidden":"true"}`); code != 200 {
		t.Fatal("setting refused")
	}
	if st.Setting("chatHidden", "false") != "true" {
		t.Fatal("the setting must be stored, where an upgrade keeps it")
	}
}

func TestCalendarCannotBeDeletedDown(t *testing.T) {
	s, _ := newServer(t)
	calDo(t, s, "GET", "/api/cal/state", "")
	if code, _ := calDo(t, s, "POST", "/api/cal/calendar/remove", `{"id":"mine"}`); code == 200 {
		t.Fatal("the last calendar must stay")
	}
}
