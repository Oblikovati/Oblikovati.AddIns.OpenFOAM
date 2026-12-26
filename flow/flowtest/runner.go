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
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

// Script is what ScriptedRunner does in place of one program: it writes the log and
// the files, and gives the exit. The paths of Files are relative to the case folder.
// With UntilCancel the program goes on until its context is cancelled. It then ends
// as a real program does: with its results after a trigger, and without results
// after a signal. A program with KillTime obeys nothing: it uses each limit of its ladder and
// then needs this time for its end after the kill. Its files stay, as those of a result that it
// wrote before. AtStart and BeforeEnd get the case folder and can be nil.
type Script struct {
	Log                string
	Files              map[string]string
	Exit               foamrun.Exit
	Err                error
	UntilCancel        bool
	KillTime           time.Duration
	AtStart, BeforeEnd func(caseFolder string)
}

// ScriptedProcess is the process ID that ScriptedRunner reports. It is above the
// largest ID of each system, so that no test can end a real process with it.
const ScriptedProcess = 1 << 30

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
	if spec.OnStart != nil {
		if err := spec.OnStart(foamrun.StartedProgram{Process: ScriptedProcess}); err != nil {
			return foamrun.Exit{Code: -1}, err
		}
	}
	return script.play(ctx, spec.Dir, logPath, ladder)
}

func (s Script) play(ctx context.Context, caseFolder, logPath string, ladder foamrun.StopLadder) (foamrun.Exit, error) {
	callHook(s.AtStart, caseFolder)
	defer callHook(s.BeforeEnd, caseFolder)
	if s.UntilCancel {
		<-ctx.Done()
		if s.KillTime > 0 {
			time.Sleep(limitsBeforeTheKill(ladder) + s.KillTime)
			return foamrun.Exit{Code: -1, StoppedBy: "kill"}, s.write(caseFolder, logPath)
		}
		if ladder.Trigger == nil {
			return foamrun.Exit{Code: -1, StoppedBy: "signal"}, os.WriteFile(logPath, []byte("Create time\n"), 0o600)
		}
		s.Exit, s.Err = foamrun.Exit{StoppedBy: "trigger"}, ladder.Trigger()
	}
	return s.Exit, errors.Join(s.Err, s.write(caseFolder, logPath))
}

// limitsBeforeTheKill is the wait of the real runner for a program that does not obey. It has no
// grace without a trigger.
func limitsBeforeTheKill(ladder foamrun.StopLadder) time.Duration {
	if ladder.Trigger == nil {
		return ladder.KillAfter
	}
	return ladder.Grace + ladder.KillAfter
}

func callHook(hook func(string), caseFolder string) {
	if hook != nil {
		hook(caseFolder)
	}
}

func (r *ScriptedRunner) scriptFor(line string) (Script, error) {
	words := strings.Fields(line)
	if slices.Contains(words, "-postProcess") {
		if script, found := r.Scripts["postProcess"]; found {
			return script, nil
		}
	}
	for _, word := range words {
		if script, found := r.Scripts[word]; found {
			return script, nil
		}
	}
	return Script{}, errors.New("no script for the command " + line + ", expected one of the scripted programs")
}

func (s Script) write(caseFolder, logPath string) error {
	return errors.Join(os.WriteFile(logPath, []byte(s.Log), 0o600), writeFiles(caseFolder, s.Files))
}

func writeFiles(caseFolder string, files map[string]string) error {
	var faults []error
	for name, content := range files {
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
