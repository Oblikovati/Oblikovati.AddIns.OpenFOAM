// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"strings"
	"unicode"
)

// allrunHead stops the script at the first failure. The script has no text of
// the study, because names are user input.
const allrunHead = `#!/bin/sh
# Runs this case. Load the OpenFOAM environment first.
# Each program writes its output to log.<program>.
unset CDPATH
cd "$(dirname -- "$0")" || exit 1
set -e
rm -f `

// meshVerdict stops after a bad mesh, because checkMesh ends with the exit
// code 0 also then. The pipeline refuses such a mesh too.
const meshVerdict = `grep -q '^Mesh OK\.' log.checkMesh || { echo "checkMesh does not accept the mesh, see log.checkMesh" >&2; exit 1; }
`

func allrunFile(ranks int) File {
	var script strings.Builder
	script.WriteString(allrunHead + StopFile + "\n")
	for _, step := range RunSteps(ranks) {
		fmt.Fprintf(&script, "echo %s\n%s > log.%s 2>&1\n", step.Program, step.commandLine(ranks), step.Program)
		if step.Program == CheckMesh.Program {
			script.WriteString(meshVerdict)
		}
	}
	return File{Path: "Allrun", Content: []byte(script.String())}
}

// patchesFile quotes the face keys, which are text of the host.
func patchesFile(notes ExportNotes) File {
	var text strings.Builder
	text.WriteString("patch\tarea_m2\tface_key\n")
	for _, p := range notes.Patches {
		fmt.Fprintf(&text, "%s\t%g\t%q\n", p.ID, p.AreaM2, p.FaceKey)
	}
	return File{Path: "patches.txt", Content: []byte(text.String())}
}

const readmeText = `Flow study: %s

This is a complete OpenFOAM case. It runs without the program that made it.
Tested OpenFOAM versions (openfoam.com): %s.

To run it, load the OpenFOAM environment and start: sh Allrun
%s
patches.txt relates each patch to its CAD face.

Units
All values are in SI units: lengths in m, velocities in m/s, flows in m3/s.

Pressure
p in the case and in the result files is the kinematic pressure in m2/s2
(pressure divided by density), relative to the reference pressure.
The reference pressure is %g Pa.
The pressure in Pa is: %g + %g * p
`

func readmeFile(c Case, notes ExportNotes) File {
	versions := make([]string, len(notes.Versions))
	for i, v := range notes.Versions {
		versions[i] = fmt.Sprintf("v%d", v)
	}
	ranks := "It runs on 1 processor."
	if c.Ranks > 1 {
		ranks = fmt.Sprintf("It runs on %d processors and needs mpirun.", c.Ranks)
	}
	text := fmt.Sprintf(readmeText, printable(notes.StudyName), strings.Join(versions, ", "), ranks,
		c.ReferencePressurePa, c.ReferencePressurePa, notes.DensityKgM3)
	return File{Path: "README.txt", Content: []byte(text)}
}

// printable removes control characters and invisible format characters, which
// can change what a terminal shows.
func printable(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, name)
}
