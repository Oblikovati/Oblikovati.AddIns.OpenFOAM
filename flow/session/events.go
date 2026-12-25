// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"encoding/json"
	"fmt"
	"strings"

	"oblikovati.org/api/wire"
)

// hostEvent is each event that Flow reads. The host sends all events to all add-ins.
type hostEvent interface {
	wire.CommandStartedEvent | wire.EnvironmentChangedEvent
}

// workFor gives the work that an event asks for, and nil for an event that is not for Flow.
func (s *Session) workFor(raw []byte) (func(), error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, fmt.Errorf("event of %d bytes: %w, expected a JSON object with a type", len(raw), err)
	}
	switch head.Type {
	case wire.EventCommandStarted:
		return readEvent(raw, s.commandStarted)
	case wire.EventEnvironmentChanged:
		return readEvent(raw, s.environmentChanged)
	}
	return nil, nil
}

func readEvent[E hostEvent](raw []byte, workFor func(E) func()) (func(), error) {
	var event E
	if err := json.Unmarshal(raw, &event); err != nil {
		return nil, fmt.Errorf("event %T: %w", event, err)
	}
	return workFor(event), nil
}

// commandStarted also comes for a disabled command, so the work itself checks the state.
func (s *Session) commandStarted(e wire.CommandStartedEvent) func() {
	switch e.Command {
	case commandOpen:
		return s.request("the workbench cannot open", s.bench.open)
	case commandFinish:
		return s.request("the workbench cannot close", s.bench.finish)
	}
	return nil
}

func (s *Session) environmentChanged(e wire.EnvironmentChangedEvent) func() {
	return s.request("the workbench cannot follow the environment", func() error { return s.bench.follow(e.ID) })
}

// request makes work whose failure the user sees in the status bar. The bar has one line, and
// the first line of an error is its cause.
func (s *Session) request(failure string, work func() error) func() {
	return func() {
		err := work()
		if err == nil || s.running.Err() != nil {
			return
		}
		s.deps.Log.Error(failure, "error", err)
		cause, _, _ := strings.Cut(err.Error(), "\n")
		if err := tell(s.bench.link, fmt.Sprintf("Flow: %s: %s", failure, cause)); err != nil {
			s.deps.Log.Error("the user did not get a message", "error", err)
		}
	}
}
