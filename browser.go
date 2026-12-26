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
func (b browserAddIn) ID() (id string) {
	_ = b.flow.guard.Do("id", func() { id = session.AddInID }) // the guard logs the error
	return id
}

// Manifest implements wasmaddin.Handler.
func (b browserAddIn) Manifest() (manifest string) {
	_ = b.flow.guard.Do("manifest", func() { manifest = manifestText }) // the guard logs the error
	return manifest
}

// Activate implements wasmaddin.Handler.
func (b browserAddIn) Activate(host client.Caller) error {
	return b.flow.guard.Do("activate", func() { b.flow.activate(host) })
}

// Deactivate implements wasmaddin.Handler. The dispatcher holds its lock during this call, and
// each host call needs this lock. A wait for the session would thus never end.
func (b browserAddIn) Deactivate() error {
	return b.flow.guard.Do("deactivate", b.flow.abandon)
}

// Notify implements wasmaddin.Handler.
func (b browserAddIn) Notify(event []byte) {
	_ = b.flow.guard.Do("notify", func() { b.flow.notify(event) }) // the guard logs the error
}

// Automation implements wasmaddin.AutomationHandler.
func (b browserAddIn) Automation(method string, req []byte) ([]byte, error) {
	return b.flow.reply("automation", func() ([]byte, error) { return b.flow.automation(method, req) })
}
