// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"oblikovati.org/flow/flow/foamrun"
)

// The exit codes. The codes above 2 are outcomes of a run.
const (
	exitComplete     = 0
	exitRefused      = 2 // usage, a file that cannot be used, or a study that is not ready
	exitNotConverged = 3
	exitDiverged     = 4
	exitStopped      = 5
	exitFailed       = 6
)

const usage = `usage:
  flowcase runtimes
  flowcase check <study.json>
  flowcase export <study.json> <snapshot.json> <folder> [-ranks N]
  flowcase run <study.json> <snapshot.json> [-ranks N] [-runtime LABEL] [-store FOLDER]
  flowcase sample <study.json> [-plane NAME:X,Y,Z:NX,NY,NZ[:SIZE]]... [-streamlines NAME:PATCH:COUNT]...
                  [-force NAME[:PATCH,PATCH,...]]... [-runtime LABEL] [-store FOLDER]

Flags can stand before, between, or after the files.
export writes into a new or empty folder.
sample makes sections, streamlines, and wall forces from the last run of the study,
without a new run. X,Y,Z is a point of the plane in m, NX,NY,NZ is its normal, SIZE
is the optional side of a limiting cube in m, and PATCH is an opening such as L0001
(or a wall such as F0001 for -force; omit patches for all walls). A plane must be
one cell or more away from an opening that is parallel to it, unless its limit cube
stays away from that opening. The exit code is that of the last run, thus 3 or 5
when the samples are not a final result. Pressures are in Pa, areas in m2, speeds
in m/s, forces in N, and moments in N*m about the origin.
Standard output has the result as JSON. Standard error has progress and messages.
Exit codes: 0 complete, 2 usage or readiness, 3 not converged, 4 diverged,
5 stopped, 6 failed.
`

// tool is the command line with what it reaches the computer through.
type tool struct {
	stdout, stderr io.Writer
	probe          foamrun.SystemProbe
	runner         foamrun.Runner
	storeRoot      func() (string, error) // the case store without -store
	window         foamrun.Window
	// watch installs the stop handler of a run. end removes it.
	watch func(parent context.Context, stderr io.Writer) (ctx context.Context, end func())
}

type command struct {
	files int
	flags []string
	stops bool // it has a program to stop, so a signal must not end the process
	run   func(tool, context.Context, arguments) verdict
}

func commandNamed(name string) (command, bool) {
	found, known := map[string]command{
		"runtimes": {files: 0, run: tool.runtimes},
		"check":    {files: 1, run: tool.check},
		"export":   {files: 3, flags: []string{"ranks"}, run: tool.export},
		"run":      {files: 2, flags: []string{"ranks", "runtime", "store"}, stops: true, run: tool.run},
		"sample":   {files: 1, flags: []string{"plane", "streamlines", "force", "runtime", "store"}, stops: true, run: tool.sample},
	}[name]
	return found, known
}

// execute runs one command line and gives its exit code.
func (t tool) execute(ctx context.Context, line []string) int {
	chosen, args, err := parseLine(line)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(t.stderr, usage)
		return exitComplete
	}
	if err != nil {
		fmt.Fprintf(t.stderr, "flowcase: %v\n%s", err, usage)
		return exitRefused
	}
	if chosen.stops { // also over the answer, which a signal must not cut
		watched, end := t.watch(ctx, t.stderr)
		defer end()
		ctx = watched
	}
	return t.answer(chosen.run(t, ctx, args))
}

// answer writes the message of a verdict and its JSON.
func (t tool) answer(v verdict) int {
	if v.err != nil {
		fmt.Fprintf(t.stderr, "flowcase: %v\n", v.err)
	}
	encoded, err := json.Marshal(v.body)
	if err != nil {
		// A number that is not finite has no JSON form.
		fmt.Fprintf(t.stderr, "flowcase: the result has no JSON form: %v\n", err)
		encoded, _ = json.Marshal(errorResult{Error: err.Error()})
		if v.code == exitComplete {
			v.code = exitFailed
		}
	}
	if _, err := fmt.Fprintf(t.stdout, "%s\n", encoded); err != nil {
		fmt.Fprintf(t.stderr, "flowcase: standard output: %v\n", err)
		return exitFailed
	}
	return v.code
}
