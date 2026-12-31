package main

import "sync"

// pending holds the files and mailto links a Mac hands over until the page has said it is ready to take them. Finder delivers them as events at any
// moment, including before the window's page exists and while it reloads, and an event emitted to a page that is not listening is lost. One flag under
// one lock decides, so nothing is queued after the page is ready and nothing is delivered before it.
type pending struct {
	mu    sync.Mutex
	ready bool
	files []string
	mails []string
}

// file reports whether the file was queued. When it was not, the page is ready and the caller delivers it now.
func (p *pending) file(f string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ready {
		return false
	}
	p.files = append(p.files, f)
	return true
}

// mail is file for a mailto link. Every link is kept, in order.
func (p *pending) mail(m string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ready {
		return false
	}
	p.mails = append(p.mails, m)
	return true
}

// markReady says the page is listening and returns what waited for it.
func (p *pending) markReady() (files, mails []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ready = true
	files, mails = p.files, p.mails
	p.files, p.mails = nil, nil
	return files, mails
}

// markUnready says the page is going away (a reload), so what arrives next waits for the next ready.
func (p *pending) markUnready() {
	p.mu.Lock()
	p.ready = false
	p.mu.Unlock()
}
