// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !unix && !windows

package foamrun_test

import (
	"context"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
)

func processExists(int) bool { return false }

// The target test-wasm of the Makefile runs this test with Node.js.
func TestASystemWithoutProcessesRefusesEachProgram(t *testing.T) {
	exit, err := foamrun.NewRunner().Run(context.Background(), foamrun.ProcessSpec{Argv: []string{"simpleFoam"}}, "log.simpleFoam", foamrun.StopLadder{})
	if exit.Code != -1 || err == nil || !strings.Contains(err.Error(), "A solve needs the desktop") || !strings.Contains(err.Error(), "simpleFoam") {
		t.Errorf("got the exit %+v and the error %v, want a refusal with the name of the program", exit, err)
	}
	if _, err := foamrun.ProcessStart(1); err == nil || !strings.Contains(err.Error(), "A solve needs the desktop") {
		t.Errorf("got the error %v, want a refusal", err)
	}
}
