// SPDX-License-Identifier: GPL-3.0-or-later

// Package hostlink is the only way from the add-in to the CAD host. It gives the geometry
// in metres, and it keeps the studies of a document in the document.
package hostlink

import (
	"fmt"

	"oblikovati.org/api/client"
)

// Link has the typed functions of the host that Flow needs.
type Link struct{ host *client.Client }

// New makes a link. The host can cancel a call that waits too long, so give it a Patient
// caller.
//
//	link := hostlink.New(hostlink.Patient(caller, time.Sleep))
func New(c client.Caller) Link { return Link{client.New(c)} }

// Client gives the typed client for the calls that need no translation, for example those
// of the panels.
//
//	_, err := link.Client().Status().SetText("Solving")
func (l Link) Client() *client.Client { return l.host }

// Document is one open document. The name is only for the user: two documents can have the
// same name.
type Document struct {
	ID     uint64
	Name   string
	Type   string // "part", "assembly", "drawing", or "presentation"
	Active bool
}

// ActiveDocument gives the document in front, and false when no document is open.
//
//	document, found, err := link.ActiveDocument()
func (l Link) ActiveDocument() (Document, bool, error) {
	listed, err := l.host.Documents().List()
	if err != nil {
		return Document{}, false, fmt.Errorf("list the open documents: %w", err)
	}
	for _, d := range listed.Documents {
		if d.Active {
			return Document{ID: d.ID, Name: d.Name, Type: d.Type, Active: true}, true, nil
		}
	}
	return Document{}, false, nil
}
