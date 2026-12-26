// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"
)

// workLog keeps the names of the work that was done.
type workLog struct {
	mu    sync.Mutex
	names []string
}

func (l *workLog) work(name string) func() {
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.names = append(l.names, name)
	}
}

func (l *workLog) expect(t *testing.T, want ...string) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !slices.Equal(l.names, want) {
		t.Errorf("got the work %q, want %q", l.names, want)
	}
}

func TestMailboxKeepsTheOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		box, log := newMailbox(), &workLog{}
		for _, name := range []string{"a", "b", "a"} {
			if !box.post(log.work(name)) {
				t.Errorf("the open mailbox refused the work %s", name)
			}
		}
		go box.serve()
		box.settle()
		log.expect(t, "a", "b", "a")
		box.close()
	})
}

func TestClosedMailboxRefusesWorkAndDropsTheRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		box, log := newMailbox(), &workLog{}
		gate, ended := make(chan struct{}), make(chan struct{})
		box.post(func() { <-gate })
		go func() { box.serve(); close(ended) }()
		synctest.Wait()
		box.post(log.work("late"))
		box.close()
		if box.post(log.work("later")) {
			t.Error("the closed mailbox accepted work")
		}
		close(gate)
		<-ended
		box.settle()
		log.expect(t)
	})
}
