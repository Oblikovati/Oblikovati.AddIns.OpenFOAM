// SPDX-License-Identifier: GPL-3.0-or-later

package hostlink_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/hostlink"
)

// The three texts are those of the host.
const (
	cancelledText = "request was cancelled before execution"
	runningText   = "accepted request may still execute; do not retry automatically"
	fullQueueText = "request was not accepted"
)

// failingHost refuses the first calls with one text, and then answers.
type failingHost struct {
	text     string
	failures int
	calls    int
}

func (h *failingHost) Call(method string, req []byte) ([]byte, error) {
	h.calls++
	if h.calls <= h.failures {
		return nil, errors.New(h.text)
	}
	return []byte(method + string(req)), nil
}

func TestPatientRepeatsOnlyCancelledCalls(t *testing.T) {
	for name, c := range map[string]struct {
		text                   string
		failures, calls, waits int
		answered               bool
	}{
		"no failure":       {"", 0, 1, 0, true},
		"cancelled 2":      {cancelledText, 2, 3, 2, true},
		"cancelled 12":     {cancelledText, 12, 13, 12, true},
		"cancelled always": {cancelledText, 99, 13, 12, false},
		"can still run":    {runningText, 1, 1, 0, false},
		"full queue":       {fullQueueText, 1, 1, 0, false},
		"other error":      {"part: no active document", 1, 1, 0, false},
	} {
		host := &failingHost{text: c.text, failures: c.failures}
		var waited []time.Duration
		reply, err := hostlink.Patient(host, func(d time.Duration) { waited = append(waited, d) }).Call("m", []byte("{}"))
		if host.calls != c.calls || len(waited) != c.waits {
			t.Errorf("%s: got %d calls and %d waits, want %d and %d", name, host.calls, len(waited), c.calls, c.waits)
		}
		for _, d := range waited {
			if d != 250*time.Millisecond {
				t.Errorf("%s: got a wait of %v, want 250ms", name, d)
			}
		}
		if c.answered && (err != nil || string(reply) != "m{}") {
			t.Errorf("%s: got %q and the error %v, want the reply of the host", name, reply, err)
		}
		if !c.answered && (err == nil || !strings.Contains(err.Error(), c.text)) {
			t.Errorf("%s: got the error %v, want the text %q", name, err, c.text)
		}
	}
}
