// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"slices"
	"sync"
)

// letter is work for the goroutine that owns the state.
//
// The topic is only for work that reads the present state of the host and needs nothing of
// its event, for example "the model of the document Pipe changed". While such a letter
// waits, a second one of the same topic brings no information, and the mailbox drops it.
// Each letter with an empty topic stays.
type letter struct {
	topic string
	work  func()
}

// mailbox is the queue in front of the state. It has no limit in length, because
// a full queue would stop the thread of the host, which all add-ins share.
type mailbox struct {
	mu      sync.Mutex
	changed *sync.Cond
	waiting []letter
	working bool // the work of a letter runs now
	closed  bool
}

func newMailbox() *mailbox {
	m := &mailbox{}
	m.changed = sync.NewCond(&m.mu)
	return m
}

// post returns at once. It gives false when the mailbox is closed, and then nobody does the
// work.
func (m *mailbox) post(l letter) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	if l.topic == "" || !slices.ContainsFunc(m.waiting, func(w letter) bool { return w.topic == l.topic }) {
		m.waiting = append(m.waiting, l)
		m.changed.Broadcast()
	}
	return true
}

// serve does the work of one letter after the other until the mailbox closes. Only one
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
	work := m.waiting[0].work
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

// close drops the letters that wait. The work that runs now goes on to its end.
func (m *mailbox) close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed, m.waiting = true, nil
	m.changed.Broadcast()
}

// settle waits until no letter waits and no work runs.
func (m *mailbox) settle() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for len(m.waiting) != 0 || m.working {
		m.changed.Wait()
	}
}
