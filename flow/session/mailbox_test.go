// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"
)

// workLog keeps the names of the letters whose work was done.
type workLog struct {
	mu    sync.Mutex
	names []string
}

func (l *workLog) letter(topic, name string) letter {
	return letter{topic: topic, work: func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.names = append(l.names, name)
	}}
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
			if !box.post(log.letter("", name)) {
				t.Errorf("the open mailbox refused the letter %s", name)
			}
		}
		go box.serve()
		box.settle()
		log.expect(t, "a", "b", "a")
		box.close()
	})
}

// The host sends model.changed for each step of an edit. One look at the present model
// answers all of them.
func TestMailboxJoinsWaitingLettersOfOneTopic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		box, log := newMailbox(), &workLog{}
		box.post(log.letter("model Pipe", "first"))
		box.post(log.letter("model Elbow", "other"))
		if !box.post(log.letter("model Pipe", "second")) {
			t.Error("the mailbox refused a letter that it can join, want true")
		}
		go box.serve()
		box.settle()
		log.expect(t, "first", "other")
		box.post(log.letter("model Pipe", "third"))
		box.settle()
		log.expect(t, "first", "other", "third")
		box.close()
	})
}

// The work of a letter can have seen the old model, so a letter that comes during this work
// is not joined.
func TestMailboxDoesNotJoinWithTheLetterInWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		box, log := newMailbox(), &workLog{}
		gate := make(chan struct{})
		box.post(letter{topic: "model Pipe", work: func() { <-gate }})
		go box.serve()
		synctest.Wait()
		box.post(log.letter("model Pipe", "second"))
		close(gate)
		box.settle()
		log.expect(t, "second")
		box.close()
	})
}

func TestClosedMailboxRefusesLettersAndDropsTheRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		box, log := newMailbox(), &workLog{}
		gate, ended := make(chan struct{}), make(chan struct{})
		box.post(letter{work: func() { <-gate }})
		go func() { box.serve(); close(ended) }()
		synctest.Wait()
		box.post(log.letter("", "late"))
		box.close()
		if box.post(log.letter("", "later")) {
			t.Error("the closed mailbox accepted a letter")
		}
		close(gate)
		<-ended
		box.settle()
		log.expect(t)
	})
}
