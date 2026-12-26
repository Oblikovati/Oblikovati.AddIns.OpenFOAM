// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
)

// A log can be cut in a line, for example when the disk is full or the program is
// killed. A number or a path from such a line looks right and is wrong.

func TestCutFileLineGivesNoFile(t *testing.T) {
	got := findFatal(t, "--> FOAM FATAL IO ERROR: (openfoam-2512)\nbad entry\n\nfile: system/fvSchemes at line 1")
	if got.File != "" || got.Line != 0 || got.Message != "bad entry" {
		t.Fatalf("got %+v", got)
	}
}

func TestCutMessageLineIsKept(t *testing.T) {
	got := findFatal(t, "--> FOAM FATAL ERROR: (openfoam-2512)\nCannot find fie")
	if got.Message != "Cannot find fie" {
		t.Fatalf("got %+v", got)
	}
}

func TestCutConvergenceLine(t *testing.T) {
	for _, cut := range []string{"SIMPLE solution converged in 8", "Time = 5"} {
		converged, iterations, err := foamlog.ReadConvergence(strings.NewReader("Time = 4\n" + cut))
		if err != nil || converged || iterations != 4 {
			t.Errorf("%q: got %v, %d, %v", cut, converged, iterations, err)
		}
	}
}

func TestCutLayerRow(t *testing.T) {
	log := layerHeader + "F0001 3720     3        3        0.00105   100\nF0002 3720     3        3        0.00105   10"
	rows, err := foamlog.ReadLayers(strings.NewReader(log))
	if err != nil || len(rows) != 1 || rows[0].Patch != "F0001" {
		t.Fatalf("got %+v, %v", rows, err)
	}
}

func TestCutCheckMeshLine(t *testing.T) {
	got, err := foamlog.ReadCheckMesh(strings.NewReader("Mesh OK.\n    cells:            23"))
	if err != nil || got.Cells != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got, err := foamlog.ReadCheckMesh(strings.NewReader("Mesh OK.")); err == nil {
		t.Fatalf("got %+v, want an error", got)
	}
}

func TestCutLeakPath(t *testing.T) {
	log := "Dumped leak path to \"/work/postProcessing/constant/leak"
	if got, ok := foamlog.LeakPathFile(strings.NewReader(log)); ok {
		t.Fatalf("got %q", got)
	}
}
