// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"testing"
	"time"
)

// The deactivation of Flow waits for this end, and the comment of Session.Shutdown counts 60 s for
// it. No test can make a process that a kill does not end, so this test adds the limits of the steps
// that follow the last limit of the ladder. A new step must also come into this list.
func TestKillEndsInAMinute(t *testing.T) {
	var sum time.Duration
	for _, limit := range []time.Duration{
		leftoverLimit,                  // the client of the stop command
		containerLimit + leftoverLimit, // the command that kills the container, and its client
		leftoverLimit,                  // the program and its children
		containerLimit + leftoverLimit, // the command that removes the container, and its client
	} {
		sum += limit
	}
	if sum != time.Minute {
		t.Errorf("got %v for the end after a kill, want 1m0s as in the comment of Session.Shutdown and in its test", sum)
	}
}
