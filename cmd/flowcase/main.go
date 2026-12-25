// SPDX-License-Identifier: GPL-3.0-or-later

// Command flowcase checks, exports, and runs a flow study without the CAD host.
package main

import (
	"context"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"oblikovati.org/flow/flow/foamrun"
)

func main() { os.Exit(run()) }

// run is apart from main, so that its deferred calls occur before the exit.
func run() int {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	// A closed pipe on the standard streams must not end this process while a
	// solver runs: the write then gives an error, and the solver is stopped in order.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	stderr := &lockedWriter{to: os.Stderr}
	ctx, end := stopOnSignal(context.Background(), signals, stderr)
	defer end()
	flowcase := tool{
		stdout: os.Stdout, stderr: stderr,
		probe: foamrun.NewSystemProbe(), runner: foamrun.NewRunner(), window: foamrun.TestedWindow,
		storeRoot: func() (string, error) { return userStoreRoot(runtime.GOOS, os.Getenv) },
	}
	return flowcase.execute(ctx, os.Args[1:])
}
