// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog_test

import (
	"errors"
	"strings"
	"testing"
	"testing/iotest"

	"oblikovati.org/flow/flow/foamlog"
)

func TestReadConvergence(t *testing.T) {
	cases := []struct {
		log        string
		converged  bool
		iterations int
	}{
		{"Time = 1\nTime = 84\n\nSIMPLE solution converged in 84 iterations\n\nEnd\n", true, 84},
		{"SIMPLE: convergence criteria\nTime = 1\nExecutionTime = 9 s\nTime = 500\nEnd\n", false, 500},
		{"Create mesh for time = 0\n", false, 0},
	}
	for _, c := range cases {
		converged, iterations, err := foamlog.ReadConvergence(strings.NewReader(c.log))
		if err != nil || converged != c.converged || iterations != c.iterations {
			t.Errorf("%q: got %v, %d, %v", c.log, converged, iterations, err)
		}
	}
}

func TestUnreadableIterationNumber(t *testing.T) {
	for _, line := range []string{"SIMPLE solution converged in many iterations", "Time = soon"} {
		_, _, err := foamlog.ReadConvergence(strings.NewReader("Time = 1\n" + line + "\n"))
		if err == nil || !strings.Contains(err.Error(), line) {
			t.Errorf("%q: got %v", line, err)
		}
	}
}

func TestReadersReportAReadError(t *testing.T) {
	broken := errors.New("disk gone")
	reader := iotest.ErrReader(broken)
	_, errFatal := foamlog.FindFatal(reader)
	_, errMesh := foamlog.ReadCheckMesh(reader)
	_, errLayers := foamlog.ReadLayers(reader)
	_, _, errConvergence := foamlog.ReadConvergence(reader)
	for _, err := range []error{errFatal, errMesh, errLayers, errConvergence} {
		if !errors.Is(err, broken) {
			t.Errorf("got %v, want the read error", err)
		}
	}
}
