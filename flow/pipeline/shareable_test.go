// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
)

// secret is in each text that comes from a program, its log, or the system.
const secret = "/home/ana/secret"

// anyPath is an absolute path of Unix or of Windows, and not a unit such as m3/s or a
// name in the case such as 0/U.
var anyPath = regexp.MustCompile(`(^|[\s"'=(:])([A-Za-z]:)?[/\\][^\s]`)

type fault struct {
	program string
	edit    func(*flowtest.Script)
}

func logs(program, log string, code int) fault {
	return fault{program, func(s *flowtest.Script) { s.Log, s.Exit.Code, s.Files = log, code, nil }}
}

// says changes only the log, so that the program still writes its files.
func says(program, log string) fault {
	return fault{program, func(s *flowtest.Script) { s.Log = log }}
}

func fails(program string, err error) fault {
	return fault{program, func(s *flowtest.Script) { s.Err = err }}
}

// writes puts one file of the case in place of the usual one. A content "/" makes a
// folder, which a reader of a file cannot read.
func writes(program, name, content string) fault {
	return fault{program, func(s *flowtest.Script) {
		previous := s.BeforeEnd
		s.BeforeEnd = func(folder string) {
			if previous != nil {
				previous(folder)
			}
			replaceFile(filepath.Join(folder, name), content)
		}
	}}
}

// replaceFile has no test to report to: a fault shows as a missing detail.
func replaceFile(path, content string) {
	err := errors.Join(os.RemoveAll(path), os.MkdirAll(filepath.Dir(path), 0o700))
	if content == "/" {
		err = errors.Join(err, os.MkdirAll(path, 0o700))
	} else {
		err = errors.Join(err, os.WriteFile(path, []byte(content), 0o600))
	}
	if err != nil {
		panic(err)
	}
}

const (
	fatalText     = "--> FOAM FATAL IO ERROR: (openfoam-2612)\n" + secret + "\n\nfile: %s at line 12.\n\n    From x\n"
	checked       = "Mesh stats\n    cells: 1\n\n***" + secret + "\nFailed 1 mesh checks.\n\nEnd\n"
	secretLeakLog = "Dumped leak path to " + secret + "/leak.vtp\n" + "--> FOAM FATAL ERROR:\n" + secret + "\n\nFOAM exiting\n"
)

// faults has one entry for each place of the package that gets a text from outside.
var faults = map[string]fault{
	"exit code":         logs("blockMesh", secret+"\n", 3),
	"no end":            logs("blockMesh", secret+"\n", 0),
	"empty log":         logs("blockMesh", "", 1),
	"fatal":             logs("blockMesh", fmt.Sprintf(fatalText, "/work/0/U"), 1),
	"fatal outside":     logs("blockMesh", fmt.Sprintf(fatalText, secret), 1),
	"fatal relative":    logs("blockMesh", fmt.Sprintf(fatalText, "secret-of-ana"), 1),
	"leak outside":      logs("snappyHexMesh", secretLeakLog, 1),
	"leak relative":     logs("snappyHexMesh", strings.Replace(secretLeakLog, secret+"/leak.vtp", "secret-of-ana.vtp", 1), 1),
	"runner":            fails("blockMesh", errors.New("exec "+secret)),
	"still runs":        fails("blockMesh", fmt.Errorf("%w: program %s", foamrun.ErrStillRuns, secret)),
	"solver still runs": fails("simpleFoam", fmt.Errorf("%w: program %s", foamrun.ErrStillRuns, secret)),
	"stopped":           {"blockMesh", func(s *flowtest.Script) { s.Exit.StoppedBy, s.Err = "kill", errors.New(secret) }},
	"mesh check":        logs("checkMesh", checked, 0),
	"bad mesh check":    logs("checkMesh", "cells: "+secret+"\nMesh OK.\nEnd\n", 0),
	"no patches":        writes("snappyHexMesh", "constant/polyMesh/boundary", secret),
	"no areas":          writes("snappyHexMesh", "constant/polyMesh/faces", secret),
	"bad layer table":   says("snappyHexMesh", "patch faces layers overall thickness\n-----\n"+secret+"\n\nEnd\n"),
	"bad monitor":       writes("simpleFoam", casegen.FlowFile("L0001"), "# Time\tsum(phi)\n"+secret+"\t1\n"),
	"no result":         writes("reconstructPar", "87/p", ""),
	"crash":             logs("simpleFoam", secret+"\n", 1),
	"no reconstruction": logs("reconstructPar", secret+"\n", 1),
}

// The study book takes Reason and Warnings into the CAD document, which other persons
// get. Thus no path and no text of a program can be in them.
func TestReasonsAndWarningsHaveNoPathAndNoTextFromOutside(t *testing.T) {
	for name, f := range faults {
		t.Run(name, func(t *testing.T) {
			pipe := newScriptedPipe(t, 4)
			pipe.change(f.program, f.edit)
			report := pipe.run(t, context.Background(), 4)
			if report.Outcome == pipeline.Complete {
				t.Fatalf("got Complete, want the fault of the script")
			}
			expectShareable(t, report, pipe.root)
			if last := lastStage(t, report); last.Detail == "" && !strings.Contains(name, "empty") && name != "no result" {
				t.Errorf("got the detail %q of %q, want the text from outside in it", last.Detail, last.Reason)
			}
		})
	}
}

func expectShareable(t *testing.T, report pipeline.Report, root string) {
	t.Helper()
	texts := append([]string{}, report.Warnings...)
	for _, stage := range report.Stages {
		texts = append(texts, stage.Reason)
	}
	for _, text := range texts {
		if strings.Contains(text, "secret") || strings.Contains(text, root) || anyPath.MatchString(text) || strings.Contains(text, "\n") {
			t.Errorf("got %q, want one line of Flow without a path", text)
		}
	}
}
