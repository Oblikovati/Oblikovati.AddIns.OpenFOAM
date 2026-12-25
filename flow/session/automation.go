// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"encoding/json"
	"fmt"
)

const methodDescribe = "flow.describe"

// description is the answer of flow.describe. The format of a method is a number that
// changes when an old caller cannot use the method any more (ADR-0012).
type description struct {
	ID      string             `json:"id"`
	Methods []automationMethod `json:"methods"`
}

type automationMethod struct {
	Name   string `json:"name"`
	Format int    `json:"format"`
}

// Automation answers a call of a different add-in. The host calls it on the thread that all
// add-ins share, so it uses no state and does not call the host. flow.describe has no
// arguments.
//
//	raw, err := flow.Automation("flow.describe", nil)
func (s *Session) Automation(method string, _ []byte) ([]byte, error) {
	if method != methodDescribe {
		return nil, fmt.Errorf("automation method %q: expected %q", method, methodDescribe)
	}
	return json.Marshal(description{ID: AddInID, Methods: []automationMethod{{Name: methodDescribe, Format: 1}}})
}
