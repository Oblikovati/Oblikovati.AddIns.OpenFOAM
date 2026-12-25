// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

// The hooks are code of the caller. A panic in one of them goes up to the caller, but the
// solver must not stay: nobody would know it any more.
func TestPanicInAHookEndsTheProgram(t *testing.T) {
	for _, hook := range []string{"start", "trigger"} {
		t.Run(hook, func(t *testing.T) {
			folder, process := t.TempDir(), 0
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			spec := foamrun.ProcessSpec{Argv: childCommand(t, "ignore", folder), Dir: folder, OnStart: func(p foamrun.StartedProgram) error {
				process = p.Process
				awaitMark(folder, "ready")
				if hook == "start" {
					panic(hook)
				}
				cancel()
				return nil
			}}
			ladder := foamrun.StopLadder{Trigger: func() error { panic(hook) }, Grace: time.Second, KillAfter: time.Second}
			if cause := panicOf(func() { _, _ = foamrun.NewRunner().Run(ctx, spec, filepath.Join(folder, "log"), ladder) }); cause != hook {
				t.Errorf("got the panic %q, want %q", cause, hook)
			}
			if process == 0 || processExists(process) {
				t.Errorf("the program %d runs after the panic", process)
			}
		})
	}
}

func panicOf(work func()) (cause string) {
	defer func() { cause, _ = recover().(string) }()
	work()
	return ""
}
