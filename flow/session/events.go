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
	wire.CommandStartedEvent | wire.EnvironmentChangedEvent | wire.BrowserNodeEvent | wire.DockableWindowChangedEvent |
		documentEvent
}

// documentEvent is document.closed. The contract has no type for it. The document is only the
// name for the user.
type documentEvent struct {
	Document string `json:"document"`
	ID       uint64 `json:"id"`
}

// eventReader gives the work that an event asks for, and nil when it asks for none.
type eventReader func(raw []byte) (func(), error)

func (s *Session) eventReaders() map[string]eventReader {
	return map[string]eventReader{
		wire.EventCommandStarted:        reads(s.commandStarted),
		wire.EventEnvironmentChanged:    reads(s.environmentChanged),
		wire.EventDocumentClosed:        reads(s.documentClosed),
		wire.EventBrowserNode:           reads(s.rowChosen),
		wire.EventDockableWindowChanged: reads(s.windowChanged),
	}
}

func reads[E hostEvent](workFor func(E) func()) eventReader {
	return func(raw []byte) (func(), error) {
		var event E
		if err := json.Unmarshal(raw, &event); err != nil {
			return nil, fmt.Errorf("event %T: %w", event, err)
		}
		return workFor(event), nil
	}
}

// workFor gives the work that an event asks for, and nil for an event that is not for Flow.
func (s *Session) workFor(raw []byte) (func(), error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, fmt.Errorf("event of %d bytes: %w, expected a JSON object with a type", len(raw), err)
	}
	if read, known := s.readers[head.Type]; known {
		return read(raw)
	}
	return nil, nil
}

// commandStarted also comes for a disabled command, so the work itself checks the state.
func (s *Session) commandStarted(e wire.CommandStartedEvent) func() {
	switch e.Command {
	case commandOpen:
		return s.command("the workbench cannot open", s.bench.open)
	case commandFinish:
		return s.command("the workbench cannot close", s.bench.finish)
	}
	return nil
}

func (s *Session) environmentChanged(e wire.EnvironmentChangedEvent) func() {
	return s.request("the workbench cannot follow the environment", func() error { return s.bench.follow(e.ID) })
}

func (s *Session) documentClosed(documentEvent) func() {
	return s.request("the workbench cannot close", s.bench.finishWithoutPart)
}

func (s *Session) windowChanged(e wire.DockableWindowChangedEvent) func() {
	if e.ID != inspectorWindow {
		return nil
	}
	return func() { s.bench.shut = !e.Visible }
}

// rowChosen is for the tree of Flow.
func (s *Session) rowChosen(e wire.BrowserNodeEvent) func() {
	switch {
	case e.Pane != treePane:
		return nil
	case e.Gesture == "select":
		return s.request("the inspector cannot open", s.bench.reopenInspector)
	case e.MenuItem == menuFinish:
		return s.command("the workbench cannot close", s.bench.finish)
	}
	return nil
}

// command is a request of the user. When it succeeds without a message, the message of the
// request before it goes away.
func (s *Session) command(failure string, work func() error) func() {
	return s.request(failure, func() error {
		before := s.bench.said
		s.bench.said = ""
		err := work()
		if err != nil || before == "" || s.bench.said != "" {
			return err
		}
		return tell(s.bench.link, "")
	})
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
		if err := s.bench.say(fmt.Sprintf("Flow: %s: %s", failure, cause)); err != nil {
			s.deps.Log.Error("the user did not get a message", "error", err)
		}
	}
}
