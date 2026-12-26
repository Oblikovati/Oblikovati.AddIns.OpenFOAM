// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"path"
	"regexp"
	"slices"

	"oblikovati.org/flow/flow/casegen"
)

// leakPathFile is where snappyHexMesh writes the path through a hole, because the case has the
// mesh in "constant".
const leakPathFile = "postProcessing/constant/leakPath.vtp"

// programFile is a file that the programs of a run write or read, beside the files that Flow
// makes: the mesh, and the fields of a time.
var programFile = regexp.MustCompile(`^(` +
	`(constant|\d+)/polyMesh/(points|faces|owner|neighbour|boundary|pointZones|faceZones|cellZones|cellLevel|pointLevel|level0Edge|surfaceIndex|refinementHistory|(boundary|cell|face|point)ProcAddressing)` +
	`|\d+(\.\d+)?/(U|p|phi|uniform/time)` +
	`)$`)

// caseFileOf gives the file of the case that a place from a log is in, or "". The place can go on
// with the names of entries after the file, for example "0/U/boundaryField/L0001". The text of a
// log can be from outside and go into the document, so only known names pass. A relative path is
// no proof: "secret-of-ana" is one too.
func caseFileOf(place string, made []casegen.File) string {
	for ; place != "." && place != "/"; place = path.Dir(place) {
		isMade := slices.ContainsFunc(made, func(f casegen.File) bool { return f.Path == place })
		if isMade || programFile.MatchString(place) {
			return place
		}
	}
	return ""
}
