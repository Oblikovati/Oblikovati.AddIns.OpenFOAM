// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"oblikovati.org/api/client"

	"oblikovati.org/flow/flow/guard"
	"oblikovati.org/flow/flow/hostlink"
)

// hostLine passes calls to the host until the session ends. The host answers from the thread
// of its window and cancels a call that waits 10 s in its queue, but it waits without a limit
// for a call that runs. A shutdown must also end when no answer comes.
type hostLine struct {
	host     client.Caller
	open     context.Context // after its end, no new call goes to the host
	patience context.Context // after its end, nobody waits for an answer
	guard    *guard.Guard
}

// errNotSent marks a call that the host never saw, so it has no effect.
var errNotSent = errors.New("not sent to the host")

type hostAnswer struct {
	reply []byte
	err   error
}

// hostFault is an error that the host gave. The user sees its text. The host repeats parts of
// a request in it, not always in quotes, so the log gets only the method.
type hostFault struct {
	method string
	error
}

// LogText is for the log of the add-in.
func (f hostFault) LogText() string { return f.method + ": the host refused the call" }

// Unwrap gives the error of the host.
func (f hostFault) Unwrap() error { return f.error }

// newLink gives the functions of the host over a line. A call that the host cancelled is
// repeated only while the line is open.
func newLink(line hostLine) hostlink.Link {
	return hostlink.New(hostlink.Patient(line, func(pause time.Duration) {
		select {
		case <-line.open.Done():
		case <-time.After(pause):
		}
	}))
}

// Call implements client.Caller. A call without an answer can still have an effect. Its
// goroutine stays until the host answers, which does no harm: the host never unloads the
// library, and the answer goes nowhere.
func (l hostLine) Call(method string, req []byte) ([]byte, error) {
	if err := l.open.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w: %w, expected a session that runs", method, errNotSent, err)
	}
	answered := make(chan hostAnswer, 1)
	l.guard.Loose("the host call "+method, func() {
		defer close(answered)
		answered <- l.ask(method, req)
	})
	select {
	case answer, complete := <-answered:
		if !complete {
			return nil, fmt.Errorf("%s: an internal error ended the call, expected an answer", method)
		}
		return answer.reply, answer.err
	case <-l.patience.Done():
		return nil, fmt.Errorf("%s: no answer of the host before the end of the session, expected one in %v", method, answerLimit)
	}
}

func (l hostLine) ask(method string, req []byte) hostAnswer {
	reply, err := l.host.Call(method, req)
	if err != nil {
		return hostAnswer{err: hostFault{method, err}}
	}
	return hostAnswer{reply: reply}
}
