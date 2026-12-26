// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest

import (
	"fmt"
	"math"
	"strings"
)

// MeshPatch is a patch of the mesh of MeshFiles.
type MeshPatch struct {
	Name   string
	Faces  int
	AreaM2 float64
}

// pipePatches are the patches of the pipe of PipeInput in OpenFOAM v2512, with the area
// of the bore and of its two ends.
func pipePatches() []MeshPatch {
	const diameterM, lengthM = 0.010, 0.100
	end := math.Pi / 4 * diameterM * diameterM
	return []MeshPatch{{"F0001", 3720, math.Pi * diameterM * lengthM}, {"L0001", 222, end}, {"L0002", 206, end}}
}

// MeshFiles are the files boundary, faces, and points of constant/polyMesh, by path in
// the case folder. The faces of a patch are equal rectangles at the same place, which
// is sufficient for a test of names, numbers, and areas. The first face of the mesh is
// on no patch.
//
//	files := flowtest.MeshFiles(flowtest.MeshPatch{Name: "F0001", Faces: 2, AreaM2: 3e-3})
func MeshFiles(patches ...MeshPatch) map[string]string {
	names := make([]string, len(patches))
	points, faces := []string{}, []string{"4(0 1 2 3)"}
	for i, p := range patches {
		names[i] = fmt.Sprintf("%s %d", p.Name, p.Faces)
		first, width := len(points), p.AreaM2/float64(max(p.Faces, 1))
		points = append(points, "(0 0 0)", "(1 0 0)", fmt.Sprintf("(1 %.10g 0)", width), fmt.Sprintf("(0 %.10g 0)", width))
		for range p.Faces {
			faces = append(faces, fmt.Sprintf("4(%d %d %d %d)", first, first+1, first+2, first+3))
		}
	}
	return map[string]string{
		"constant/polyMesh/boundary": BoundaryFile(names...),
		"constant/polyMesh/faces":    meshList("faceList", faces),
		"constant/polyMesh/points":   meshList("vectorField", points),
	}
}

func meshList(class string, entries []string) string {
	return fmt.Sprintf("FoamFile\n{\n    version     2.0;\n    format      ascii;\n    class       %s;\n}\n// * * * //\n\n%d\n(\n%s\n)\n\n// *** //\n",
		class, len(entries), strings.Join(entries, "\n"))
}
