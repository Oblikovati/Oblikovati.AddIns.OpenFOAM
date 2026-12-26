// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/flowtest"
)

func TestMeshFilesHaveTheFacesOfEachPatch(t *testing.T) {
	files := flowtest.MeshFiles(flowtest.MeshPatch{Name: "F0001", Faces: 2, AreaM2: 3e-3}, flowtest.MeshPatch{Name: "L0001"})
	for path, want := range map[string]string{
		"constant/polyMesh/boundary": "nFaces          2;",
		"constant/polyMesh/faces":    "\n3\n(\n4(0 1 2 3)\n4(0 1 2 3)\n4(0 1 2 3)\n)",
		"constant/polyMesh/points":   "\n8\n(\n(0 0 0)\n(1 0 0)\n(1 0.0015 0)\n(0 0.0015 0)\n",
	} {
		if !strings.Contains(files[path], want) {
			t.Errorf("%s has no %q:\n%s", path, want, files[path])
		}
	}
}
