// SPDX-License-Identifier: GPL-3.0-or-later

package hostlink

import (
	"fmt"
	"strings"
	"time"

	"oblikovati.org/api/client"
)

const (
	// cancelledCall is in the error of the host for a call that waited 10 s in its queue.
	// Only this text proves that the call did not run. The others, "may still execute" and
	// "was not accepted", give no such proof or tell that the queue is full.
	cancelledCall = "cancelled before execution"
	maxRepeats    = 12
	repeatPause   = 250 * time.Millisecond
)

type patientCaller struct {
	host client.Caller
	wait func(time.Duration)
}

// Patient repeats a call that the host cancelled before it ran, at most 12 times with a
// pause of 250 ms. It gives each other error back at once, because such a call can have
// an effect already.
//
//	caller := hostlink.Patient(host, time.Sleep)
func Patient(c client.Caller, wait func(time.Duration)) client.Caller {
	return patientCaller{host: c, wait: wait}
}

// Call implements client.Caller.
//
//	reply, err := caller.Call("documents.list", nil)
func (p patientCaller) Call(method string, req []byte) ([]byte, error) {
	for repeats := 0; ; repeats++ {
		reply, err := p.host.Call(method, req)
		if err == nil || !strings.Contains(err.Error(), cancelledCall) {
			return reply, err
		}
		if repeats == maxRepeats {
			return nil, fmt.Errorf("%s: the host cancelled %d calls, expected an answer: %w", method, repeats+1, err)
		}
		p.wait(repeatPause)
	}
}
