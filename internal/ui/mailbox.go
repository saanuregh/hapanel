package ui

import "sync"

// Mailbox delivers thread-safe UI closures from background goroutines to the
// UI thread, waking either the live MyGo window or a headless RunLoop.
type Mailbox struct {
	mu     sync.Mutex
	fns    []func()
	wake   func()
	notify chan struct{}
	closed bool
}

// NewMailbox creates a pure-Go channel-backed mailbox.
func NewMailbox() (*Mailbox, error) {
	return &Mailbox{notify: make(chan struct{}, 1)}, nil
}

// Post queues fn to run on the UI thread and wakes the active UI loop.
func (m *Mailbox) Post(fn func()) {
	if m == nil || fn == nil {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.fns = append(m.fns, fn)
	wake := m.wake
	notify := m.notify
	m.mu.Unlock()

	if wake != nil {
		wake()
		return
	}
	select {
	case notify <- struct{}{}:
	default:
	}
}

// Drain executes all queued closures on the caller's (UI) thread.
func (m *Mailbox) Drain() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if len(m.fns) == 0 {
		m.mu.Unlock()
		return
	}
	batch := m.fns
	m.fns = nil
	m.mu.Unlock()
	for _, fn := range batch {
		fn()
	}
}

// Close stops accepting new closures.
func (m *Mailbox) Close() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	m.closed = true
	m.wake = nil
	m.mu.Unlock()
	return nil
}
