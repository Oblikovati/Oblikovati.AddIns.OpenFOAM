// SPDX-License-Identifier: GPL-3.0-or-later

package hostlink_test

import (
	"strings"
	"testing"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/hosttest"
)

func TestActiveDocument(t *testing.T) {
	desk := hosttest.NewDesk()
	l := hostlink.New(desk)
	if _, found, err := l.ActiveDocument(); found || err != nil {
		t.Errorf("got a document %v and the error %v on an empty desk", found, err)
	}
	first := desk.AddPart("Pipe", pipeWithAxes())
	desk.AddPart("Elbow", pipeWithAxes())
	desk.Activate(first)
	got, found, err := l.ActiveDocument()
	if want := (hostlink.Document{ID: first, Name: "Pipe", Type: "part", Active: true}); !found || err != nil || got != want {
		t.Errorf("got %+v, %v, and the error %v, want %+v", got, found, err, want)
	}
	desk.FailNext(wire.MethodDocumentsList, "no answer")
	if _, _, err := l.ActiveDocument(); err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Errorf("got the error %v, want the text of the host", err)
	}
	if status, err := l.Client().Documents().List(); err != nil || len(status.Documents) != 2 {
		t.Errorf("got %v and the error %v from the client, want 2 documents", status, err)
	}
}
