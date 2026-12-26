// SPDX-License-Identifier: GPL-3.0-or-later

// Package foamrun finds OpenFOAM installations, changes a program request into a
// process description, and runs and stops the process. The search reaches the
// computer only through SystemProbe, and a run only through Runner.
package foamrun

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Request is one program to run in one case folder. RunName is the first part of
// the name of the container, and CaseDir is an absolute path.
type Request struct {
	RunName, CaseDir, Program string
	Args                      []string
	Ranks                     int
}

// ProcessSpec is the argument list and working folder of one process. The other
// commands are for a container, which is not a child of the process, and they are
// empty for a native run: StopArgv asks the container to end, KillArgv ends it
// immediately, and RemoveArgv makes sure that no container of the name is there.
// The name is different for each specification, so use one only for one run. Engine
// and Container are the parts of these commands that EndLeftover needs.
//
// OnStart can be nil. The runner calls it after the start and before it waits, and
// it gets what EndLeftover needs after a crash of this process. An error of OnStart
// ends the program.
type ProcessSpec struct {
	Argv                           []string
	Dir                            string
	StopArgv, KillArgv, RemoveArgv []string
	Engine, Container              string
	OnStart                        func(StartedProgram) error
}

// Runtime is one usable OpenFOAM installation and the method to start programs
// in it.
type Runtime interface {
	Label() string
	Version() Version
	Process(r Request) (ProcessSpec, error)
}

// SystemProbe is the only access to the computer. Output runs argv without a
// shell and returns the standard output.
type SystemProbe interface {
	Env(name string) string
	Glob(pattern string) []string
	ReadFile(path string) ([]byte, error)
	Output(ctx context.Context, argv ...string) ([]byte, error)
}

var permittedPrograms = []string{
	"blockMesh", "snappyHexMesh", "checkMesh", "decomposePar", "simpleFoam", "reconstructPar", "postProcess",
}

// programLine checks a request and returns the program with its arguments, with
// mpirun in front of it for more than one rank.
func programLine(r Request) ([]string, error) {
	if err := checkRequest(r); err != nil {
		return nil, err
	}
	var line []string
	if r.Ranks > 1 {
		line = []string{"mpirun", "-np", strconv.Itoa(r.Ranks)}
	}
	line = append(line, r.Program)
	if r.Ranks > 1 {
		line = append(line, "-parallel")
	}
	return append(line, r.Args...), nil
}

func checkRequest(r Request) error {
	if !slices.Contains(permittedPrograms, r.Program) {
		return fmt.Errorf("program %q: expected one of %s", r.Program, strings.Join(permittedPrograms, ", "))
	}
	if r.Ranks < 1 {
		return fmt.Errorf("ranks %d: expected 1 or more", r.Ranks)
	}
	if !isAbsolute(r.CaseDir) {
		return fmt.Errorf("case folder %q: expected an absolute path", r.CaseDir)
	}
	return nil
}

// isAbsolute also accepts a slash path on Windows, where it names a path inside
// a container or a Unix layer.
func isAbsolute(folder string) bool {
	return path.IsAbs(folder) || filepath.IsAbs(folder)
}
