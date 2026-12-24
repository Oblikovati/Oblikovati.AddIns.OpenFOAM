// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
)

const layerHeader = "patch faces        layers        overall thickness\n" +
	"               target   mesh     [m]       [%]\n" +
	"----- -----    -----    ----     ---       ---\n"

func TestLayerTable(t *testing.T) {
	log := layerHeader + "F0003 5600     3        3        0.000632  100     \n"
	rows, err := foamlog.ReadLayers(strings.NewReader(log))
	want := []foamlog.LayerRow{{Patch: "F0003", Faces: 5600, Requested: 3, Obtained: 3, ThicknessPercent: 100}}
	if err != nil || !slices.Equal(rows, want) {
		t.Fatalf("got %+v, %v", rows, err)
	}
}

func TestLayerTableEndsAtTheEmptyLine(t *testing.T) {
	log := "patch faces    layers avg thickness[m]\n                      near-wall overall\n" +
		"----- -----    ------ --------- -------\nF0001 3840     3      0.000289  0.00105 \n\n" +
		layerHeader + "F0001 3720     3        2.5      0.00105   81.5    \nF0002 0        3        0        0         0       \n\n" +
		"Layer mesh : cells:23004  faces:70938  points:25003\n"
	rows, err := foamlog.ReadLayers(strings.NewReader(log))
	want := []foamlog.LayerRow{
		{Patch: "F0001", Faces: 3720, Requested: 3, Obtained: 2.5, ThicknessPercent: 81.5},
		{Patch: "F0002", Requested: 3},
	}
	if err != nil || !slices.Equal(rows, want) {
		t.Fatalf("got %+v, %v", rows, err)
	}
}

func TestRunWithoutLayers(t *testing.T) {
	rows, err := foamlog.ReadLayers(strings.NewReader("Mesh snapped in = 1 s.\nEnd\n"))
	if err != nil || len(rows) != 0 {
		t.Fatalf("got %+v, %v", rows, err)
	}
}

func TestBadLayerRow(t *testing.T) {
	for _, row := range []string{"F0001 3720 3", "F0001 many 3 3 0.001 100"} {
		_, err := foamlog.ReadLayers(strings.NewReader(layerHeader + row + "\n"))
		if err == nil || !strings.Contains(err.Error(), row) {
			t.Errorf("row %q: got error %v", row, err)
		}
	}
}

func TestCheckMesh(t *testing.T) {
	got, err := foamlog.ReadCheckMesh(strings.NewReader("Mesh stats\n    cells:            23004\n\nMesh OK.\n\nEnd\n"))
	if err != nil || !got.OK || got.Cells != 23004 || len(got.FailedChecks) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	log := "    cells:            11844\n ***Concave cells (using face planes) found, number of cells: 111\n" +
		"  <<Writing 111 concave cells to set concaveCells\n\nFailed 1 mesh checks.\n"
	got, err = foamlog.ReadCheckMesh(strings.NewReader(log))
	want := []string{"***Concave cells (using face planes) found, number of cells: 111"}
	if err != nil || got.OK || got.Cells != 11844 || !slices.Equal(got.FailedChecks, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestOneFailedVerdictMakesTheMeshBad(t *testing.T) {
	failed, ok := " ***bad cells\nFailed 1 mesh checks.\n", "Mesh OK.\n"
	for _, log := range []string{ok + failed, failed + ok} {
		got, err := foamlog.ReadCheckMesh(strings.NewReader(log))
		if err != nil || got.OK || !slices.Equal(got.FailedChecks, []string{"***bad cells"}) {
			t.Errorf("%q: got %+v, %v", log, got, err)
		}
	}
}

func TestUnreadableCellCount(t *testing.T) {
	_, err := foamlog.ReadCheckMesh(strings.NewReader("    cells:            many\nMesh OK.\n"))
	if err == nil || !strings.Contains(err.Error(), "many") {
		t.Fatalf("got %v", err)
	}
}

func TestLayerTableWithoutRows(t *testing.T) {
	for _, log := range []string{layerHeader, layerHeader + "\nEnd\n", "patch faces    layers  overall thickness\n"} {
		if rows, err := foamlog.ReadLayers(strings.NewReader(log)); err == nil {
			t.Errorf("%q: got %+v, want an error", log, rows)
		}
	}
}

func TestCheckMeshWithoutVerdict(t *testing.T) {
	got, err := foamlog.ReadCheckMesh(strings.NewReader("    cells:            5\n"))
	if err == nil || got.OK {
		t.Fatalf("got %+v, %v; want an error", got, err)
	}
}

func TestLeakPathFile(t *testing.T) {
	cases := map[string]string{
		"/work/postProcessing/constant/leakPath.vtp":        "postProcessing/constant/leakPath.vtp",
		"/home/x/case/postProcessing/constant/leakPath.vtp": "postProcessing/constant/leakPath.vtp",
		"/work/constant/leakPath.vtp":                       "constant/leakPath.vtp",
	}
	for dumped, want := range cases {
		got, ok := foamlog.LeakPathFile(strings.NewReader("x\nDumped leak path to \"" + dumped + "\"\n"))
		if !ok || got != want {
			t.Errorf("%s: got %q, %v; want %q", dumped, got, ok, want)
		}
	}
	if got, ok := foamlog.LeakPathFile(strings.NewReader("End\n")); ok {
		t.Errorf("got %q for a log without leak", got)
	}
}
