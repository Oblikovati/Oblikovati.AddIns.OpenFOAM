// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
)

// After a new start of the computer, a session with the ID of the old program belongs to
// different programs. An error would then block the study without a reason.
func TestEndLeftoverIgnoresAProgramFromBeforeTheLastStartOfTheComputer(t *testing.T) {
	folder := t.TempDir()
	started := crashedHost(t, "leave", folder)
	child := grandchildID(t, folder)
	defer func() {
		if process, err := os.FindProcess(child); err == nil {
			_ = process.Kill()
		}
	}()
	awaitEnd(t, started.Process)
	_, ticks, _ := strings.Cut(started.Start, "/")
	for start, blocked := range map[string]bool{
		"6f1c9a52-0000-4000-8000-000000000000/" + ticks: false,
		started.Start: true,
		"":            true, // no evidence for a new start of the computer
	} {
		started.Start = start
		if err := foamrun.EndLeftover(context.Background(), started); (err != nil) != blocked {
			t.Errorf("start %q: got the error %v, want an error: %t", start, err, blocked)
		}
	}
	if !processExists(child) {
		t.Error("the process of the other program was ended")
	}
}
