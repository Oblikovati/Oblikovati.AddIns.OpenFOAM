// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"oblikovati.org/flow/flow/foamrun"
)

// Script is what ScriptedRunner does in place of one program: it writes the log and
// the files, and gives the exit. The paths of Files are relative to the case folder.
// With UntilCancel the program goes on until its context is cancelled. It then ends
// as a real program does: with its results after a trigger, and without results
// after a signal. AtStart and BeforeEnd get the case folder and can be nil.
type Script struct {
	Log                string
	Files              map[string]string
	Exit               foamrun.Exit
	Err                error
	UntilCancel        bool
	AtStart, BeforeEnd func(caseFolder string)
}

// ScriptedRunner is a foamrun.Runner that starts no process. It records the calls.
type ScriptedRunner struct {
	Scripts map[string]Script // by program name

	mutex  sync.Mutex
	events []string
}

// Run does the script of the program in the argument list of spec.
//
//	exit, err := runner.Run(ctx, spec, logPath, ladder)
func (r *ScriptedRunner) Run(ctx context.Context, spec foamrun.ProcessSpec, logPath string, ladder foamrun.StopLadder) (foamrun.Exit, error) {
	line := strings.Join(spec.Argv[1:], " ")
	script, err := r.scriptFor(line)
	if err != nil {
		return foamrun.Exit{Code: -1}, err
	}
	if err := ctx.Err(); err != nil {
		return foamrun.Exit{Code: -1}, err
	}
	r.record("start " + line)
	defer r.record("end " + line)
	callHook(script.AtStart, spec.Dir)
	defer callHook(script.BeforeEnd, spec.Dir)
	if script.UntilCancel {
		<-ctx.Done()
		if ladder.Trigger == nil {
			return foamrun.Exit{Code: -1, StoppedBy: "signal"}, os.WriteFile(logPath, []byte("Create time\n"), 0o600)
		}
		script.Exit, script.Err = foamrun.Exit{StoppedBy: "trigger"}, ladder.Trigger()
	}
	return script.Exit, errors.Join(script.Err, script.write(spec.Dir, logPath))
}

func callHook(hook func(string), caseFolder string) {
	if hook != nil {
		hook(caseFolder)
	}
}

func (r *ScriptedRunner) scriptFor(line string) (Script, error) {
	for _, word := range strings.Fields(line) {
		if script, found := r.Scripts[word]; found {
			return script, nil
		}
	}
	return Script{}, errors.New("no script for the command " + line + ", expected one of the scripted programs")
}

func (s Script) write(caseFolder, logPath string) error {
	faults := []error{os.WriteFile(logPath, []byte(s.Log), 0o600)}
	for name, content := range s.Files {
		path := filepath.Join(caseFolder, filepath.FromSlash(name))
		faults = append(faults, os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(content), 0o600))
	}
	return errors.Join(faults...)
}

func (r *ScriptedRunner) record(event string) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.events = append(r.events, event)
}

// Events gives "start" and "end" with the command line of each program, in the
// order in which they occurred.
//
//	events := runner.Events() // "start blockMesh", "end blockMesh", ...
func (r *ScriptedRunner) Events() []string {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return slices.Clone(r.events)
}

// Commands gives the command lines of the programs that started.
//
//	lines := runner.Commands() // "blockMesh", "snappyHexMesh -overwrite", ...
func (r *ScriptedRunner) Commands() []string {
	var lines []string
	for _, event := range r.Events() {
		if line, started := strings.CutPrefix(event, "start "); started {
			lines = append(lines, line)
		}
	}
	return lines
}
