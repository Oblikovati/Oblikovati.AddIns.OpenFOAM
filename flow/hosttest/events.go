// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"encoding/json"
	"fmt"

	"oblikovati.org/api/wire"
)

// outbox has the events that nobody got yet.
type outbox struct {
	events  [][]byte
	hear    func(raw []byte) // nil when nobody listens
	sending bool
}

// documentEvent is document.created, document.activated, and document.closed. The contract has no type for
// them. The ID is a number, and the document is only the name for the user.
type documentEvent struct {
	Type     string `json:"type"`
	Document string `json:"document"`
	ID       uint64 `json:"id"`
}

// commandEndedEvent is command.ended. The contract has no type for it.
type commandEndedEvent struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Failed  bool   `json:"failed"`
}

type event interface {
	documentEvent | commandEndedEvent | wire.CommandStartedEvent | wire.ModelChangedEvent | wire.EnvironmentChangedEvent | wire.DockableWindowChangedEvent | wire.ViewportPickedEvent |
		wire.BrowserNodeEvent | wire.PanelValueChangedEvent | wire.PromptAnsweredEvent | wire.TaskPanelClosedEvent | wire.ManipulatorDragEvent
}

// OnEvent sets the function that gets each event from now on, as the Notify of an add-in.
// The desk calls it one time after the other and holds no lock, so the function can call
// the desk.
//
//	desk.OnEvent(session.Notify)
func (d *Desk) OnEvent(hear func(raw []byte)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.outbox.hear = hear
}

// announce puts an event at the end of the outbox. The caller holds the lock.
func announce[E event](d *Desk, e E) {
	raw, err := json.Marshal(e)
	if err != nil {
		panic(fmt.Sprintf("the event %+v cannot be written: %v, expected finite numbers", e, err))
	}
	d.outbox.events = append(d.outbox.events, raw)
}

// sendEvents empties the outbox. Only one goroutine sends at a time, so the events stay in
// their order. An event of a call from inside the event function waits for its turn.
func (d *Desk) sendEvents() {
	if !d.startSending() {
		return
	}
	for {
		raw, hear, more := d.nextEvent()
		if !more {
			return
		}
		if hear != nil {
			hear(raw)
		}
	}
}

func (d *Desk) startSending() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.outbox.sending {
		return false
	}
	d.outbox.sending = true
	return true
}

// nextEvent also ends the sending, in the same lock that finds the outbox empty. A new event
// can thus not stay in the outbox.
func (d *Desk) nextEvent() (raw []byte, hear func([]byte), more bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.outbox.events) == 0 {
		d.outbox.sending = false
		return nil, nil, false
	}
	raw, d.outbox.events = d.outbox.events[0], d.outbox.events[1:]
	return raw, d.outbox.hear, true
}
