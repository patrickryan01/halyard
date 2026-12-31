package main

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

// A file or link that arrives before the page is ready waits, every mailto is kept in order, and after ready nothing waits.
func TestPendingHoldsEverythingUntilTheClientIsReady(t *testing.T) {
	var p pending
	if !p.file("/a.pdf") || !p.mail("mailto:a@x.test") || !p.mail("mailto:b@x.test") || !p.file("/b.docx") {
		t.Fatal("things arriving before ready must be queued")
	}
	files, mails := p.markReady()
	if !reflect.DeepEqual(files, []string{"/a.pdf", "/b.docx"}) || !reflect.DeepEqual(mails, []string{"mailto:a@x.test", "mailto:b@x.test"}) {
		t.Fatalf("%v %v", files, mails)
	}
	if p.file("/c.pdf") || p.mail("mailto:c@x.test") {
		t.Fatal("after ready the caller delivers at once")
	}
	if f, m := p.markReady(); len(f)+len(m) != 0 {
		t.Fatalf("a second ready finds %v %v", f, m)
	}
	// a reload: the page is gone until it says ready again
	p.markUnready()
	if !p.mail("mailto:d@x.test") {
		t.Fatal("during a reload a link must wait")
	}
	if _, m := p.markReady(); !reflect.DeepEqual(m, []string{"mailto:d@x.test"}) {
		t.Fatalf("%v", m)
	}
}

// Arrivals racing the ready event are each delivered exactly once, either queued and returned by markReady or refused for immediate delivery.
func TestPendingRaceWithReadyLosesNothing(t *testing.T) {
	for round := 0; round < 200; round++ {
		var p pending
		var mu sync.Mutex
		got := map[string]int{}
		var wg sync.WaitGroup
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				m := fmt.Sprintf("mailto:%d@x.test", i)
				if !p.mail(m) {
					mu.Lock()
					got[m]++
					mu.Unlock()
				}
			}(i)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, mails := p.markReady()
			mu.Lock()
			for _, m := range mails {
				got[m]++
			}
			mu.Unlock()
		}()
		wg.Wait()
		if len(got) != 20 {
			t.Fatalf("round %d: %d of 20 delivered", round, len(got))
		}
		for m, n := range got {
			if n != 1 {
				t.Fatalf("%s delivered %d times", m, n)
			}
		}
	}
}
