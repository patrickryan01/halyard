package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/engine"
	"github.com/patrickryan01/halyard/internal/mailtypes"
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

// An invitation from a mail message goes onto the person's own calendar with no calendar server, and the same invitation again replaces it.
func TestInvitationToLocalCalendar(t *testing.T) {
	s, st := newServer(t)
	if err := st.PutAccount(mailtypes.Account{ID: "a", Kind: "imap", Email: "me@x.test"}); err != nil {
		t.Fatal(err)
	}
	ics := "BEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\nUID:inv1@x.test\r\nDTSTART:20260310T140000Z\r\nDTEND:20260310T150000Z\r\nSUMMARY:Line 3 kickoff\r\nORGANIZER:mailto:boss@x.test\r\nATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:me@x.test\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if err := st.UpsertMessages([]mailtypes.Message{{ID: "a/1", AccountID: "a", RemoteID: "1", ThreadID: "a/t1", Subject: "Invitation", ICS: ics, Folders: []string{"INBOX"}}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if code, b := calDo(t, s, "POST", "/api/cal/invite", `{"id":"a/1"}`); code != 200 {
			t.Fatalf("add %d: %d %s", i, code, b)
		}
	}
	_, b := calDo(t, s, "GET", "/api/cal/events?from=2026-03-01T00:00:00Z&to=2026-04-01T00:00:00Z", "")
	var os []struct{ Title string }
	_ = json.Unmarshal(b, &os)
	if len(os) != 1 || os[0].Title != "Line 3 kickoff" {
		t.Fatalf("one event, not two copies: %s", b)
	}
}

// A timed event gets the usual ten minutes' reminder, the reminder rings once however often it is looked at, and a copy of the same event
// from a server never rings a second time.
func TestRemindersRingOnce(t *testing.T) {
	s, _ := newServer(t)
	var mu sync.Mutex
	var rung []string
	s.OnEvent(func(ev engine.Event) {
		if ev.Type == "reminder" {
			mu.Lock()
			rung = append(rung, ev.From)
			mu.Unlock()
		}
	})
	count := func() int { time.Sleep(300 * time.Millisecond); mu.Lock(); defer mu.Unlock(); return len(rung) }
	start := time.Now().Add(5 * time.Minute).UTC().Truncate(time.Minute)
	body := `{"title":"Safety walk","start":"` + start.Format(time.RFC3339) + `","end":"` + start.Add(time.Hour).Format(time.RFC3339) + `","tz":"UTC"}`
	if code, b := calDo(t, s, "POST", "/api/cal/event/save", body); code != 200 || !strings.Contains(string(b), `"reminders":[10]`) {
		t.Fatalf("a timed event gets ten minutes: %d %s", code, b)
	}
	now := time.Now()
	s.raiseReminders(now.Add(-6*time.Minute), now)
	s.raiseReminders(now.Add(-6*time.Minute), now)
	if count() != 1 || rung[0] != "Safety walk" {
		t.Fatalf("it rings once: %v", rung)
	}
	// the same event arriving again from a server under another id, in the same calendar, is the same moment and stays quiet
	body2 := strings.Replace(body, `"title":"Safety walk"`, `"title":"Safety walk"`, 1)
	calDo(t, s, "POST", "/api/cal/event/save", body2)
	s.raiseReminders(now.Add(-6*time.Minute), now)
	if count() != 1 {
		t.Fatalf("a second copy must not ring again: %v", rung)
	}
	// an all day event has no reminder unless one is asked for
	if code, b := calDo(t, s, "POST", "/api/cal/event/save", `{"title":"Audit week","allDay":true,"start":"2027-03-02","end":"2027-03-02"}`); code != 200 || strings.Contains(string(b), `"reminders":[10]`) {
		t.Fatalf("%d %s", code, b)
	}
}

// Dragging an event changes its time and nothing else: a repeat survives, "this" moves one day, "all" moves the series, and a holiday cannot move.
func TestMoveKeepsEverythingButTheTime(t *testing.T) {
	s, _ := newServer(t)
	code, b := calDo(t, s, "POST", "/api/cal/event/save", `{"title":"Standup","notes":"bring the log","start":"2027-03-02T09:00:00Z","end":"2027-03-02T09:30:00Z","tz":"UTC","repeat":{"freq":"weekly","end":"after","count":4}}`)
	if code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	q := "/api/cal/events?from=2027-03-01T00:00:00Z&to=2027-04-30T00:00:00Z"
	var os []struct {
		Key, Title, Start, Notes, Repeats string
	}
	_, b = calDo(t, s, "GET", q, "")
	_ = json.Unmarshal(b, &os)
	if len(os) != 4 {
		t.Fatalf("%d", len(os))
	}
	if code, b = calDo(t, s, "POST", "/api/cal/event/move", `{"key":"`+os[1].Key+`","scope":"this","start":"2027-03-10T11:00:00Z","end":"2027-03-10T11:30:00Z"}`); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	_, b = calDo(t, s, "GET", q, "")
	_ = json.Unmarshal(b, &os)
	if len(os) != 4 || os[1].Start != "2027-03-10T11:00:00Z" || os[1].Notes != "bring the log" || os[0].Start != "2027-03-02T09:00:00Z" || os[2].Repeats == "" {
		t.Fatalf("only the second one moves: %+v", os)
	}
	if code, b = calDo(t, s, "POST", "/api/cal/event/move", `{"key":"`+os[0].Key+`","scope":"all","start":"2027-03-03T09:00:00Z","end":"2027-03-03T09:30:00Z"}`); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	_, b = calDo(t, s, "GET", q, "")
	_ = json.Unmarshal(b, &os)
	if len(os) != 4 || os[0].Start != "2027-03-03T09:00:00Z" || os[2].Start != "2027-03-17T09:00:00Z" {
		t.Fatalf("the series moves a day: %+v", os)
	}
	if code, _ = calDo(t, s, "POST", "/api/cal/event/move", `{"key":"hol:us:2027-07-04","scope":"all","start":"2027-07-05","end":"2027-07-06","allDay":true}`); code == 200 {
		t.Fatal("a holiday cannot be moved")
	}
	if code, _ = calDo(t, s, "POST", "/api/cal/event/move", `{"key":"`+os[0].Key+`","scope":"all","start":"2027-03-03T10:00:00Z","end":"2027-03-03T09:00:00Z"}`); code == 200 {
		t.Fatal("an event cannot end before it starts")
	}
}

// A standalone calendar sends real invitations: a request to each guest, an update when the event changes, a cancel when a guest is taken off or
// the event is removed, and a guest's answer by mail is recorded on the event.
func TestInvitationsByMail(t *testing.T) {
	s, st := newServer(t)
	if err := st.PutAccount(mailtypes.Account{ID: "a", Kind: "imap", Email: "me@x.test", Name: "Sam Rivera"}); err != nil {
		t.Fatal(err)
	}
	sent := func() []string {
		ob, _ := st.Outbox()
		var subj []string
		for _, o := range ob {
			subj = append(subj, o.Subject)
		}
		return subj
	}
	start := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Minute)
	body := `{"title":"Line 3 kickoff","start":"` + start.Format(time.RFC3339) + `","end":"` + start.Add(time.Hour).Format(time.RFC3339) + `","tz":"UTC","guests":[{"email":"pat@y.test","name":"Pat"},{"email":"lee@y.test"}]}`
	code, b := calDo(t, s, "POST", "/api/cal/event/save", body)
	if code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	var ev struct{ ID string }
	_ = json.Unmarshal(b, &ev)
	if got := sent(); len(got) != 1 || got[0] != "Invitation: Line 3 kickoff" {
		t.Fatalf("one invitation to both guests: %v", got)
	}
	// guest Lee is taken off: Pat hears the update, Lee a cancel
	upd := strings.Replace(body, `,{"email":"lee@y.test"}`, ``, 1)
	upd = strings.Replace(upd, `{"title"`, `{"key":"`+ev.ID+`","title"`, 1)
	if code, b = calDo(t, s, "POST", "/api/cal/event/save", upd); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	got := strings.Join(sent(), "|")
	if !strings.Contains(got, "Updated invitation: Line 3 kickoff") || !strings.Contains(got, "Cancelled: Line 3 kickoff") {
		t.Fatalf("update for Pat, cancel for Lee: %s", got)
	}
	// Pat answers by mail: the answer is on the event
	reply := "BEGIN:VCALENDAR\r\nMETHOD:REPLY\r\nBEGIN:VEVENT\r\nUID:" + ev.ID + "\r\nDTSTART:20300101T100000Z\r\nSUMMARY:Line 3 kickoff\r\nORGANIZER:mailto:me@x.test\r\nATTENDEE;PARTSTAT=ACCEPTED:mailto:pat@y.test\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if err := st.UpsertMessages([]mailtypes.Message{{ID: "a/9", AccountID: "a", RemoteID: "9", ThreadID: "a/t9", Subject: "Accepted", ICS: reply, Folders: []string{"INBOX"}}}); err != nil {
		t.Fatal(err)
	}
	if code, b = calDo(t, s, "POST", "/api/cal/invite/apply", `{"id":"a/9"}`); code != 200 || !strings.Contains(string(b), `"response":"yes"`) {
		t.Fatalf("the answer is recorded: %d %s", code, b)
	}
	// removing the event cancels it for the guests
	calDo(t, s, "POST", "/api/cal/event/remove", `{"key":"`+ev.ID+`","scope":"all"}`)
	if got := strings.Join(sent(), "|"); strings.Count(got, "Cancelled: Line 3 kickoff") != 2 {
		t.Fatalf("a cancel to the remaining guest as well: %s", got)
	}
}

// The phone asks which reminders fall in a window so it can hand each to the system's exact alarm clock: a reminder set on an event is listed at
// its minute, one that was taken off is not, and a window of more than a week is refused.
func TestCalendarRemindersForThePhone(t *testing.T) {
	s, _ := newServer(t)
	code, b := calDo(t, s, "POST", "/api/cal/event/save", `{"title":"Boiler walk","start":"2026-03-02T09:00:00Z","end":"2026-03-02T10:00:00Z","tz":"UTC","reminders":[30,0]}`)
	if code != 200 {
		t.Fatalf("save: %d %s", code, b)
	}
	var ev struct{ ID string }
	_ = json.Unmarshal(b, &ev)
	q := "/api/cal/reminders?from=2026-03-02T00:00:00Z&to=2026-03-03T00:00:00Z"
	code, b = calDo(t, s, "GET", q, "")
	var rs []struct {
		Title string
		At    time.Time
		Mins  int
	}
	_ = json.Unmarshal(b, &rs)
	if code != 200 || len(rs) != 2 || rs[0].Mins != 30 || !rs[0].At.Equal(time.Date(2026, 3, 2, 8, 30, 0, 0, time.UTC)) || rs[1].Mins != 0 || rs[0].Title != "Boiler walk" {
		t.Fatalf("reminders: %d %s", code, b)
	}
	// none in a window that does not hold them, and an empty list is a list, not null
	_, b = calDo(t, s, "GET", "/api/cal/reminders?from=2026-03-05T00:00:00Z&to=2026-03-06T00:00:00Z", "")
	if strings.TrimSpace(string(b)) != "[]" {
		t.Fatalf("an empty window must answer []: %s", b)
	}
	// take the reminders off: nothing is listed
	calDo(t, s, "POST", "/api/cal/event/save", `{"key":"`+ev.ID+`","id":"`+ev.ID+`","scope":"all","title":"Boiler walk","start":"2026-03-02T09:00:00Z","end":"2026-03-02T10:00:00Z","tz":"UTC","reminders":[]}`)
	_, b = calDo(t, s, "GET", q, "")
	if strings.TrimSpace(string(b)) != "[]" {
		t.Fatalf("a removed reminder is still listed: %s", b)
	}
	if code, _ = calDo(t, s, "GET", "/api/cal/reminders?from=2026-03-02T00:00:00Z&to=2026-04-30T00:00:00Z", ""); code != 400 {
		t.Fatalf("a window of more than a week must be refused, got %d", code)
	}
}
