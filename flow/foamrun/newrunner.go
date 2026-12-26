// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix || windows

package foamrun

// NewRunner is the runner for the programs of this computer. In a browser it refuses each
// program.
//
// Example: exit, err := foamrun.NewRunner().Run(ctx, spec, "/cases/s1/log.simpleFoam",
// foamrun.StopLadder{Trigger: writeStopFile, Grace: time.Minute, KillAfter: 15 * time.Second})
func NewRunner() Runner { return runner{containerLimit: containerLimit} }
