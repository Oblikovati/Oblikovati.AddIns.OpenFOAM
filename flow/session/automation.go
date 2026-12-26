// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"encoding/json"
	"fmt"

	"oblikovati.org/api/wire"
)

// Automation answers a call of a different add-in, a script, or an agent. The host calls it on
// the thread that all add-ins share, so it uses no state and does not call the host. Flow has
// only the reserved method, which lists the other methods (ADR-0012). It has no arguments.
//
//	raw, err := flow.Automation(wire.AutomationDescribe, nil)
func (s *Session) Automation(method string, _ []byte) ([]byte, error) {
	if method != wire.AutomationDescribe {
		return nil, fmt.Errorf("automation method %q: expected %q", method, wire.AutomationDescribe)
	}
	// The client of the API refuses null, so the list is empty and not nil.
	return json.Marshal(wire.AutomationDescription{Methods: []wire.AutomationMethodInfo{}})
}
