// SPDX-License-Identifier: GPL-3.0-or-later

// Command flowcase checks, exports, runs, and samples a flow study without the CAD host.
package main

import (
	"context"
	"os"
	"runtime"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
)

func main() {
	flowcase := tool{
		stdout: os.Stdout, stderr: &lockedWriter{to: os.Stderr},
		probe: foamrun.NewSystemProbe(), runner: foamrun.NewRunner(), window: foamrun.TestedWindow,
		storeRoot: func() (string, error) { return pipeline.UserStoreRoot(runtime.GOOS, os.Getenv) },
		watch:     watchProcessSignals,
	}
	os.Exit(flowcase.execute(context.Background(), os.Args[1:]))
}
