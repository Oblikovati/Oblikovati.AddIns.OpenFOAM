// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"oblikovati.org/api/client"

	"oblikovati.org/flow/flow/session"
)

// browserAddIn gives the add-in to the browser host. It has no build tag, so the unit tests
// run it with the dispatcher of the API module.
type browserAddIn struct{ flow *addIn }

// ID implements wasmaddin.Handler.
func (b browserAddIn) ID() string { return session.AddInID }

// Manifest implements wasmaddin.Handler.
func (b browserAddIn) Manifest() string { return manifestText }

// Activate implements wasmaddin.Handler.
func (b browserAddIn) Activate(host client.Caller) error {
	b.flow.activate(host)
	return nil
}

// Deactivate implements wasmaddin.Handler. The dispatcher holds its lock during this call, and
// each host call needs this lock. A wait for the session would thus never end.
func (b browserAddIn) Deactivate() error {
	b.flow.abandon()
	return nil
}

// Notify implements wasmaddin.Handler.
func (b browserAddIn) Notify(event []byte) { b.flow.notify(event) }

// Automation implements wasmaddin.AutomationHandler.
func (b browserAddIn) Automation(method string, req []byte) ([]byte, error) {
	return b.flow.automation(method, req)
}
