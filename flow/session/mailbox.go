// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"slices"
	"sync"
)

// mailbox is the queue of the work for the goroutine that owns the state. It has no limit in
// length, because a full queue would stop the thread of the host, which all add-ins share.
type mailbox struct {
	mu      sync.Mutex
	changed *sync.Cond
	waiting []func()
	working bool // a piece of work runs now
	helpers int  // workers that will post a result
	closed  bool
}

func newMailbox() *mailbox {
	m := &mailbox{}
	m.changed = sync.NewCond(&m.mu)
	return m
}

// post returns at once. It gives false when the mailbox is closed, and then nobody does the
// work.
func (m *mailbox) post(work func()) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	m.waiting = append(m.waiting, work)
	m.changed.Broadcast()
	return true
}

// serve does one piece of work after the other until the mailbox closes. Only one
// goroutine calls it, and this goroutine owns the state.
func (m *mailbox) serve() {
	defer m.rest() // a panic also ends the work
	for work := m.next(); work != nil; work = m.next() {
		work()
	}
}

// next ends the work before it, and waits. It gives nil when the mailbox is closed.
func (m *mailbox) next() func() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.working = false
	m.changed.Broadcast()
	for len(m.waiting) == 0 && !m.closed {
		m.changed.Wait()
	}
	if m.closed {
		return nil
	}
	work := m.waiting[0]
	m.waiting = slices.Delete(m.waiting, 0, 1)
	m.working = true
	return work
}

func (m *mailbox) rest() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.working = false
	m.changed.Broadcast()
}

// close drops the work that waits. The work that runs now goes on to its end.
func (m *mailbox) close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed, m.waiting = true, nil
	m.changed.Broadcast()
}

// expect counts a worker that will post its result, until the call of ended.
func (m *mailbox) expect() (ended func()) {
	m.count(1)
	return func() { m.count(-1) }
}

func (m *mailbox) count(change int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.helpers += change
	m.changed.Broadcast()
}

// settle waits until no work waits and none runs, also in a helper.
func (m *mailbox) settle() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for len(m.waiting) != 0 || m.working || m.helpers != 0 {
		m.changed.Wait()
	}
}
