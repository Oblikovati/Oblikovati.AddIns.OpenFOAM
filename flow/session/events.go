// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
)

// hostEvent is each event that Flow reads. The host sends all events to all add-ins.
type hostEvent interface {
	wire.CommandStartedEvent | wire.EnvironmentChangedEvent | wire.BrowserNodeEvent | wire.DockableWindowChangedEvent |
		wire.ModelChangedEvent | wire.PanelValueChangedEvent | wire.PromptAnsweredEvent |
		wire.ViewportPickedEvent | wire.TaskPanelClosedEvent | wire.ManipulatorDragEvent | documentEvent
}

// documentEvent is document.activated and document.closed. The contract has no type for them.
// The document is only the name for the user.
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
		wire.EventDocumentActivated:     reads(s.documentActivated),
		wire.EventDocumentClosed:        reads(s.documentClosed),
		wire.EventModelChanged:          reads(s.modelChanged),
		wire.EventPanelValueChanged:     reads(s.valueChanged),
		wire.EventPromptAnswered:        reads(s.promptAnswered),
		wire.EventBrowserNode:           reads(s.rowChosen),
		wire.EventViewportPicked:        reads(s.picked),
		wire.EventTaskPanelClosed:       reads(s.panelClosed),
		wire.EventDockableWindowChanged: reads(s.windowChanged),
		wire.EventManipulatorDrag:       reads(s.manipulatorDragged),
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

// commandStarted also comes for a disabled command, so the work itself checks the state. A
// command of the host ends the typing, so that its value is in the document soon. It is too late
// for a save of the document: the host has written the file before this event comes, and the
// value then makes the document a changed one again.
func (s *Session) commandStarted(e wire.CommandStartedEvent) func() {
	if c := commandWith(e.Command); c.work != nil {
		return s.studio.command(c.failure, c.work)
	}
	return s.studio.request(failedSave, s.studio.endTyping)
}

func (s *Session) environmentChanged(e wire.EnvironmentChangedEvent) func() {
	return s.studio.request("the workbench cannot follow the environment", func() error { return s.studio.follow(e.ID) })
}

func (s *Session) documentActivated(e documentEvent) func() {
	return s.studio.request(failedShow, func() error { return s.studio.activated(e.ID) })
}

func (s *Session) documentClosed(e documentEvent) func() {
	return s.studio.request(failedClose, func() error { return s.studio.closed(e.ID) })
}

func (s *Session) modelChanged(wire.ModelChangedEvent) func() {
	return s.studio.request(failedShow, s.studio.modelChanged)
}

func (s *Session) valueChanged(e wire.PanelValueChangedEvent) func() {
	switch e.WindowId {
	case panels.InspectorWindow:
		return s.studio.request(failedSave, func() error { return s.studio.edited(e.ControlId, e.Value) })
	case panels.OpeningTaskPanel:
		return s.studio.request(failedOpeningUI, func() error { return s.studio.draftEdited(e.ControlId, e.Value) })
	case panels.WallTaskPanel:
		return s.studio.request(failedWallUI, func() error { return s.studio.wallDraftEdited(e.ControlId, e.Value) })
	case panels.LocalMeshTaskPanel:
		return s.studio.request(failedLocalMeshUI, func() error { return s.studio.localMeshDraftEdited(e.ControlId, e.Value) })
	}
	return nil
}

func (s *Session) picked(e wire.ViewportPickedEvent) func() {
	switch e.PickID {
	case panels.OpeningTaskPanel:
		return s.studio.request(failedAdd, func() error { return s.studio.picked(e) })
	case panels.StreamTaskPanel:
		return s.studio.request(failedStream, func() error { return s.studio.streamPicked(e) })
	case panels.ProbeTaskPanel:
		return s.studio.request(failedProbe, func() error { return s.studio.probePicked(e) })
	case panels.ForceTaskPanel:
		return s.studio.request(failedForce, func() error { return s.studio.forcePicked(e) })
	case panels.WallTaskPanel:
		return s.studio.request(failedWall, func() error { return s.studio.wallPicked(e) })
	case panels.LocalMeshTaskPanel:
		return s.studio.request(failedLocalMesh, func() error { return s.studio.localMeshPicked(e) })
	}
	return nil
}

func (s *Session) panelClosed(e wire.TaskPanelClosedEvent) func() {
	switch e.ID {
	case panels.OpeningTaskPanel:
		return s.studio.request(failedAdd, func() error { return s.studio.panelClosed(e.Accepted) })
	case panels.StreamTaskPanel:
		return s.studio.request(failedStream, func() error { return s.studio.streamPanelClosed(e.Accepted) })
	case panels.ProbeTaskPanel:
		return s.studio.request(failedProbe, func() error { return s.studio.probePanelClosed(e.Accepted) })
	case panels.ForceTaskPanel:
		return s.studio.request(failedForce, func() error { return s.studio.forcePanelClosed(e.Accepted) })
	case panels.WallTaskPanel:
		return s.studio.request(failedWall, func() error { return s.studio.wallPanelClosed(e.Accepted) })
	case panels.LocalMeshTaskPanel:
		return s.studio.request(failedLocalMesh, func() error { return s.studio.localMeshPanelClosed(e.Accepted) })
	}
	return nil
}

func (s *Session) promptAnswered(e wire.PromptAnsweredEvent) func() {
	return func() { s.studio.handlePrompt(e.ID, e.Answer) }
}

func (s *Session) manipulatorDragged(e wire.ManipulatorDragEvent) func() {
	if e.Phase != "end" {
		return nil
	}
	if e.Gizmo == sectionGizmo && e.Handle == sectionHandle {
		return s.studio.request(failedSection, func() error { return s.studio.sectionDragged(e) })
	}
	if e.Gizmo == insideGizmo && e.Handle == insideHandle {
		return s.studio.request(failedPreview, func() error { return s.studio.insidePointDragged(e) })
	}
	return nil
}

func (s *Session) windowChanged(e wire.DockableWindowChangedEvent) func() {
	switch e.ID {
	case panels.InspectorWindow:
		return func() { s.studio.bench.shut = !e.Visible }
	case panels.MonitorWindow:
		return func() { s.studio.bench.monitorChanged(e.Visible) }
	}
	return nil
}

// rowChosen is for the tree of Flow. A menu row works on the row below the menu.
func (s *Session) rowChosen(e wire.BrowserNodeEvent) func() {
	if e.Pane != panels.TreePane {
		return nil
	}
	if e.Gesture == "select" {
		return s.studio.request(failedShow, func() error { return s.studio.selectRow(e.Node) })
	}
	c, known := menuCommands[e.MenuItem]
	if !known {
		return nil
	}
	return s.studio.command(c.failure, func(owner *studio) error { return owner.workOnRow(e.Node, c.work) })
}

// command is a request of the user. When it succeeds without a message, the message of the
// request before it goes away.
func (s *studio) command(failure string, work func(*studio) error) func() {
	return s.request(failure, func() error {
		before := s.bench.said
		s.bench.said, s.held = "", heldResults{} // a success removes the text, so a fault must tell it again
		err := errors.Join(s.flush(), work(s))
		if err != nil || before == "" || s.bench.said != "" {
			return err
		}
		return tell(s.bench.link, "")
	})
}

// request makes work whose failure the user sees in the status bar. The bar has one line, and
// the first line of an error is its cause.
func (s *studio) request(failure string, work func() error) func() {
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
