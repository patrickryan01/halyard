package calsync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/dav"
	"github.com/patrickryan01/halyard/internal/localcal"
	"github.com/patrickryan01/halyard/internal/store"
)

type fakeRemote struct {
	url   string
	objs  map[string]*dav.Object // by url
	n     int
	down  bool
	puts  []string
	dels  []string
	stale bool // refuse an If-Match that is old
}

func newRemote() *fakeRemote {
	return &fakeRemote{url: "/dav/cal/me/calendars/mine/", objs: map[string]*dav.Object{}}
}
func (f *fakeRemote) Collections(ctx context.Context, kind string) ([]dav.Collection, error) {
	if f.down {
		return nil, errors.New("offline")
	}
	return []dav.Collection{{URL: f.url, Name: "Mine", Kind: "calendar"}}, nil
}
func (f *fakeRemote) Events(ctx context.Context, cal string, from, to time.Time) ([]dav.Object, error) {
	var out []dav.Object
	for _, o := range f.objs {
		out = append(out, *o)
	}
	return out, nil
}
func (f *fakeRemote) Put(ctx context.Context, ref, ct, data, etag string) (string, error) {
	if f.down {
		return "", errors.New("offline")
	}
	if o, ok := f.objs[ref]; ok && etag != "" && etag != o.ETag {
		return "", errors.New("the server did not save it (412)")
	}
	f.n++
	tag := fmt.Sprint("t", f.n)
	f.objs[ref] = &dav.Object{URL: ref, ETag: tag, Data: data}
	f.puts = append(f.puts, ref)
	return tag, nil
}
func (f *fakeRemote) Delete(ctx context.Context, ref, etag string) error {
	if f.down {
		return errors.New("offline")
	}
	delete(f.objs, ref)
	f.dels = append(f.dels, ref)
	return nil
}
func (f *fakeRemote) set(uid, title string) {
	f.n++
	u := f.url + uid + ".ics"
	f.objs[u] = &dav.Object{URL: u, ETag: fmt.Sprint("t", f.n), Data: "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTART:20270310T140000Z\r\nDTEND:20270310T150000Z\r\nSUMMARY:" + title + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"}
}

type memStore struct {
	cals []store.Calendar
	evs  map[string]localcal.Event
}

func newMem() *memStore                                  { return &memStore{evs: map[string]localcal.Event{}} }
func (m *memStore) Calendars() ([]store.Calendar, error) { return m.cals, nil }
func (m *memStore) PutCalendar(c store.Calendar) error {
	for i := range m.cals {
		if m.cals[i].ID == c.ID {
			m.cals[i] = c
			return nil
		}
	}
	m.cals = append(m.cals, c)
	return nil
}
func (m *memStore) CalendarEvents(all bool, cals ...string) ([]localcal.Event, error) {
	var out []localcal.Event
	for _, e := range m.evs {
		if len(cals) == 0 || e.Calendar == cals[0] {
			out = append(out, e)
		}
	}
	return out, nil
}
func (m *memStore) PutCalendarEvents(es ...localcal.Event) error {
	for _, e := range es {
		m.evs[e.ID] = e
	}
	return nil
}

var now = time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)

func run(t *testing.T, m *memStore, r *fakeRemote) Result {
	t.Helper()
	res, err := Run(context.Background(), m, r, "hearth", "", now)
	if err != nil {
		t.Fatal(err)
	}
	return res
}
func byTitle(m *memStore, title string) (localcal.Event, bool) {
	for _, e := range m.evs {
		if e.Title == title {
			return e, true
		}
	}
	return localcal.Event{}, false
}

func TestPullThenEditPushesAndNeverLoses(t *testing.T) {
	m, r := newMem(), newRemote()
	r.set("a@h", "Line review")
	if res := run(t, m, r); res.Pulled != 1 {
		t.Fatalf("%+v", res)
	}
	e, ok := byTitle(m, "Line review")
	if !ok || e.Dirty || e.RemoteHref == "" || len(m.cals) != 1 || m.cals[0].Source != "hearth" {
		t.Fatalf("%+v %+v", e, m.cals)
	}
	// edited here: it goes up with the etag it was read at
	e.Title, e.Dirty = "Line review moved", true
	m.evs[e.ID] = e
	if res := run(t, m, r); res.Pushed != 1 {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(r.objs[e.RemoteHref].Data, "Line review moved") {
		t.Fatal("the server did not get the change")
	}
	// a new event made here, offline first
	n := localcal.Event{ID: "new@halyard", Calendar: m.cals[0].ID, Title: "Offline one", Start: now, End: now.Add(time.Hour), Dirty: true}
	m.evs[n.ID] = n
	r.down = true
	if _, err := Run(context.Background(), m, r, "hearth", "", now); err == nil {
		t.Fatal("offline is an error to report")
	}
	if got := m.evs[n.ID]; !got.Dirty {
		t.Fatal("an offline event stays marked changed")
	}
	r.down = false
	if res := run(t, m, r); res.Pushed != 1 {
		t.Fatalf("it goes up when the server is back: %+v", res)
	}
	if got := m.evs[n.ID]; got.Dirty || got.RemoteHref == "" {
		t.Fatalf("%+v", got)
	}
}

func TestBothChangedKeepsBothCopies(t *testing.T) {
	m, r := newMem(), newRemote()
	r.set("a@h", "Quote review")
	run(t, m, r)
	e, _ := byTitle(m, "Quote review")
	e.Title, e.Dirty = "Quote review (mine)", true
	m.evs[e.ID] = e
	r.set("a@h", "Quote review (theirs)") // a new etag on the server
	res := run(t, m, r)
	if res.Conflicts != 1 {
		t.Fatalf("%+v", res)
	}
	theirs, ok1 := byTitle(m, "Quote review (theirs)")
	mine, ok2 := byTitle(m, "Quote review (mine) (your change)")
	if !ok1 || !ok2 || theirs.ID != e.ID || mine.ID == e.ID {
		t.Fatalf("both copies must be here: %+v", m.evs)
	}
	// and the kept copy then goes to the server as an event of its own
	if len(r.objs) != 2 {
		t.Fatalf("the server holds both now: %d", len(r.objs))
	}
}

func TestRemovedThereIsArchivedHereAndNeverPurged(t *testing.T) {
	m, r := newMem(), newRemote()
	r.set("a@h", "Shift swap")
	run(t, m, r)
	delete(r.objs, r.url+"a@h.ics") // Hearth archived it
	if res := run(t, m, r); res.Archived != 1 {
		t.Fatalf("%+v", res)
	}
	e, _ := byTitle(m, "Shift swap")
	if e.Removed == nil {
		t.Fatal("it must be archived here so it can be put back")
	}
	// put back: it is a new event for the server
	e = localcal.Restore(e, now)
	m.evs[e.ID] = e
	run(t, m, r)
	if _, ok := r.objs[r.url+safeName(e.ID)+".ics"]; !ok && len(r.puts) == 0 {
		t.Fatalf("a restored event goes back to the server: %v", r.puts)
	}
}

func TestChangedHereRemovedThereComesBack(t *testing.T) {
	m, r := newMem(), newRemote()
	r.set("a@h", "Audit")
	run(t, m, r)
	e, _ := byTitle(m, "Audit")
	e.Title, e.Dirty = "Audit rescheduled", true
	m.evs[e.ID] = e
	delete(r.objs, r.url+"a@h.ics")
	run(t, m, r)
	got, _ := byTitle(m, "Audit rescheduled")
	if got.Removed != nil || got.Dirty || len(r.objs) != 1 {
		t.Fatalf("the unsent change survives and goes back: %+v objs=%d", got, len(r.objs))
	}
}

func TestRemoveHereDeletesThereButKeepsTheArchive(t *testing.T) {
	m, r := newMem(), newRemote()
	r.set("a@h", "Toolbox talk")
	run(t, m, r)
	e, _ := byTitle(m, "Toolbox talk")
	es, _ := localcal.Remove(e, e.Start, localcal.ScopeAll, now)
	m.evs[es[0].ID] = es[0]
	run(t, m, r)
	if len(r.dels) != 1 {
		t.Fatalf("deleted on the server: %v", r.dels)
	}
	if got := m.evs[e.ID]; got.Removed == nil || got.Dirty {
		t.Fatalf("still in the archive here, and clean: %+v", got)
	}
}
