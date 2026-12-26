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
`

// allrunClean removes what an earlier run made, so that the solver starts at time
// 0 with the files of 0/: it continues from the last time folder otherwise. The
// time folders of the case are whole numbers, but a person can change deltaT, and
// then there are names such as 0.5 and 1e-05. Each other name is kept, and also 0.
// The first check refuses a line end, because grep looks at each line alone.
const allrunClean = `# Remove the results of an earlier run.
rm -rf -- postProcessing constant/polyMesh
for folder in [0-9]*; do
  case $folder in *[!0-9.e+-]*) continue ;; esac
  case ${folder%%e*} in *[1-9]*) ;; *) continue ;; esac
  echo "$folder" | grep -Eq '^[0-9]+([.][0-9]+)?(e[+-]?[0-9]+)?$' || continue
  if [ -d "$folder" ]; then rm -rf -- "$folder"; fi
done
for folder in processor[0-9]* processors[0-9]*; do
  number=${folder#processor}
  number=${number#s}
  case $number in *[!0-9]*) continue ;; esac
  if [ -d "$folder" ]; then rm -rf -- "$folder"; fi
done
`

// meshVerdict stops after a bad mesh, because checkMesh ends with the exit
// code 0 also then. The pipeline refuses such a mesh too.
const meshVerdict = `grep -q '^Mesh OK\.' log.checkMesh || { echo "checkMesh does not accept the mesh, see log.checkMesh" >&2; exit 1; }
`

func allrunFile(ranks int) File {
	var script strings.Builder
	script.WriteString(allrunHead + allrunClean + "rm -f -- " + StopFile)
	for _, step := range RunSteps(ranks) {
		script.WriteString(" log." + step.Program)
	}
	script.WriteString("\n")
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
Allrun first removes the results of an earlier run: the time folders other than
0 (for example 110, 0.5, or 1e-05), processor*, postProcessing, constant/polyMesh, and its logs.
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
