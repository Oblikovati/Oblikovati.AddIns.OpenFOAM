// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
)

func testRuntimes() []foamrun.Runtime {
	return []foamrun.Runtime{
		foamrun.NewNative("/opt/openfoam2612", foamrun.Version{API: 2612}),
		foamrun.NewContainer(foamrun.ContainerConfig{Engine: "docker", Image: "opencfd/openfoam-run:2606"}),
	}
}

func TestProcessAcceptsEachPermittedProgram(t *testing.T) {
	programs := []string{"blockMesh", "snappyHexMesh", "checkMesh", "decomposePar", "simpleFoam",
		"reconstructPar", "postProcess"}
	for _, runtime := range testRuntimes() {
		for _, program := range programs {
			request := foamrun.Request{RunName: "r", CaseDir: "/cases/s1", Program: program, Ranks: 1}
			if _, err := runtime.Process(request); err != nil {
				t.Errorf("%s %s: %v", runtime.Label(), program, err)
			}
		}
	}
}

func TestProcessRefusesAProgramOutsideTheList(t *testing.T) {
	for _, runtime := range testRuntimes() {
		_, err := runtime.Process(foamrun.Request{RunName: "r", CaseDir: "/cases/s1", Program: "sh", Ranks: 1})
		if err == nil || !strings.Contains(err.Error(), `"sh"`) || !strings.Contains(err.Error(), "simpleFoam") {
			t.Errorf("%s: got %v, want an error that names sh and the list", runtime.Label(), err)
		}
	}
}

func TestProcessRefusesAWrongRequest(t *testing.T) {
	wrong := map[string]foamrun.Request{
		"ranks 0":    {RunName: "r", CaseDir: "/c", Program: "checkMesh"},
		"ranks -2":   {RunName: "r", CaseDir: "/c", Program: "checkMesh", Ranks: -2},
		`"cases/s1"`: {RunName: "r", CaseDir: "cases/s1", Program: "checkMesh", Ranks: 1},
	}
	for _, runtime := range testRuntimes() {
		for value, request := range wrong {
			if _, err := runtime.Process(request); err == nil || !strings.Contains(err.Error(), value) {
				t.Errorf("%s: got %v, want an error with %q", runtime.Label(), err, value)
			}
		}
	}
}
