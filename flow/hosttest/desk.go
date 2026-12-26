// SPDX-License-Identifier: GPL-3.0-or-later

// Package hosttest has a fake CAD host in memory for the tests of the other packages. It
// refuses what the live host refuses. The rules come from the source of the host at
// commit 2c4865d44 of next/live. An error has the name of the method and then the text of
// the host. A list in a text has the form of Go.
package hosttest

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
)

// Desk is a fake host. It implements client.Caller, and its methods can be called at the
// same time. A method of the host that Flow does not use yet gives an error with its name.
type Desk struct {
	mu       sync.Mutex
	calls    []string
	failures map[string][]string // the texts for the next calls of a method
	outbox   outbox

	documents    []*openDocument // the ID is the place + 1, and a closed one is nil
	recent       []*openDocument // the open ones, the last active one at the end
	active       *openDocument   // nil when no document is open
	commands     []wire.CommandInfo
	environments map[string]wire.EnvironmentSpec
	environment  string // the active one, or ""
	layout       wire.WorkspaceLayoutSpec
	layoutBefore wire.WorkspaceLayoutSpec // from before the environment
	panes        map[string]wire.BrowserPaneSpec
	windows      map[string]wire.DockableWindowSpec
	taskPanels   map[string]wire.TaskPanelSpec
	menus        map[menuPlace][]wire.ContextMenuItemSpec
	statusText   string
	pick         *wire.BeginPickArgs // nil when the user picks nothing
	prompts      []wire.ShowPromptArgs
	selection    []string
	highlights   map[string]highlightSet
}

// openDocument is a document with all that belongs to it. Only a part has bodies.
type openDocument struct {
	id        uint64
	name      string
	kind      string // "part" or "assembly"
	bodies    []deskBody
	interests []types.DocumentInterestRecord
	undo      [][]types.DocumentInterestRecord // the interests before each edit
	graphics  map[string]wire.SetClientGraphicsArgs
	legends   []wire.ViewportLegendSpec
	handles   map[string][]wire.ManipulatorHandleSpec
}

// NewDesk makes a host without a document.
//
//	desk := hosttest.NewDesk()
//	link := hostlink.New(desk)
func NewDesk() *Desk {
	return &Desk{
		failures:     map[string][]string{},
		environments: map[string]wire.EnvironmentSpec{},
		panes:        map[string]wire.BrowserPaneSpec{},
		windows:      map[string]wire.DockableWindowSpec{},
		taskPanels:   map[string]wire.TaskPanelSpec{},
		menus:        map[menuPlace][]wire.ContextMenuItemSpec{},
		highlights:   map[string]highlightSet{},
	}
}

// Call implements client.Caller. The events of the call are sent before it returns, or by
// a different call that sends events now.
//
//	reply, err := desk.Call("documents.list", nil)
func (d *Desk) Call(method string, req []byte) ([]byte, error) {
	d.mu.Lock()
	reply, err := d.answer(method, req)
	d.mu.Unlock()
	d.sendEvents()
	return reply, err
}

func (d *Desk) answer(method string, req []byte) ([]byte, error) {
	d.calls = append(d.calls, method)
	if texts := d.failures[method]; len(texts) > 0 {
		d.failures[method] = texts[1:]
		return nil, errors.New(texts[0])
	}
	act, served := methods[method]
	if !served {
		return nil, fmt.Errorf("the fake desk does not serve the method %q, expected one that flow/hosttest has", method)
	}
	return act(d, method, req)
}

// Calls gives the methods of all calls, the oldest first.
//
//	solved := slices.Contains(desk.Calls(), wire.MethodClientGraphicsSet)
func (d *Desk) Calls() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.calls)
}

// FailNext makes the next call of a method fail with exactly this text. With more than one
// text for a method, each call takes one, the first one first.
//
//	desk.FailNext(wire.MethodBodyList, "request was cancelled before execution")
func (d *Desk) FailNext(method, message string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.failures[method] = append(d.failures[method], message)
}

// change runs an edit of a test under the lock and then sends its events.
func (d *Desk) change(edit func()) {
	func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		edit()
	}()
	d.sendEvents()
}

// AddPart opens a new part with one solid and makes it the active document. The snapshot is
// in metres. The host sends document.created and document.activated.
//
//	id := desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
func (d *Desk) AddPart(name string, snap domain.Snapshot) uint64 {
	return d.addDocument(&openDocument{name: name, kind: partKind, bodies: []deskBody{newBody(solidBody, snap)}})
}

// AddEmptyPart opens a new part without a body and makes it the active document.
//
//	id := desk.AddEmptyPart("Pipe")
func (d *Desk) AddEmptyPart(name string) uint64 {
	return d.addDocument(&openDocument{name: name, kind: partKind})
}

// AddAssembly opens a new assembly without parts and makes it the active document.
//
//	id := desk.AddAssembly("Pump")
func (d *Desk) AddAssembly(name string) uint64 {
	return d.addDocument(&openDocument{name: name, kind: "assembly"})
}

func (d *Desk) addDocument(added *openDocument) uint64 {
	d.change(func() {
		added.id = uint64(len(d.documents) + 1)
		added.graphics = map[string]wire.SetClientGraphicsArgs{}
		added.handles = map[string][]wire.ManipulatorHandleSpec{}
		d.documents = append(d.documents, added)
		announce(d, documentEvent{Type: wire.EventDocumentCreated, Document: added.name, ID: added.id})
		d.bringToFront(added)
	})
	return added.id
}

// Activate makes a document the active one. It panics for an unknown document.
//
//	desk.Activate(id)
func (d *Desk) Activate(document uint64) {
	d.change(func() {
		if part := d.mustOpen(document); part != d.active {
			d.bringToFront(part)
		}
	})
}

func (d *Desk) bringToFront(part *openDocument) {
	d.active = part
	d.recent = append(withoutDocument(d.recent, part), part)
	announce(d, documentEvent{Type: wire.EventDocumentActivated, Document: part.name, ID: part.id})
}

// CloseDocument closes a document without a question. The document that was active before it
// comes to the front. The host sends document.closed, and document.activated only when a
// document is left. It panics for an unknown document.
//
//	desk.CloseDocument(id)
func (d *Desk) CloseDocument(document uint64) {
	d.change(func() {
		closed := d.mustOpen(document)
		d.documents[document-1], d.recent = nil, withoutDocument(d.recent, closed)
		announce(d, documentEvent{Type: wire.EventDocumentClosed, Document: closed.name, ID: closed.id})
		if closed != d.active {
			return
		}
		d.active = nil
		if len(d.recent) != 0 {
			d.bringToFront(d.recent[len(d.recent)-1])
		}
	})
}

func withoutDocument(documents []*openDocument, gone *openDocument) []*openDocument {
	return slices.DeleteFunc(slices.Clone(documents), func(o *openDocument) bool { return o == gone })
}

// mustOpen is for the calls of a test, where a wrong number is a fault of the test.
func (d *Desk) mustOpen(document uint64) *openDocument {
	part, err := d.open(document)
	if err != nil {
		panic(fmt.Sprintf("%v, expected a number from AddPart", err))
	}
	return part
}

// open finds a document. The number 0 is the active one.
func (d *Desk) open(document uint64) (*openDocument, error) {
	if document == 0 && d.active == nil {
		return nil, errors.New("no active document")
	}
	if document == 0 {
		return d.active, nil
	}
	if document > uint64(len(d.documents)) || d.documents[document-1] == nil {
		return nil, fmt.Errorf("document %d: not open", document)
	}
	return d.documents[document-1], nil
}
