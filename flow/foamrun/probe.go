// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"context"
	"os"
	"path/filepath"
)

type computerProbe struct{}

// NewSystemProbe is the probe of this computer. A cancel of the context of Output
// kills the command with all its children.
//
// Example: found := foamrun.Discover(ctx, foamrun.NewSystemProbe(), "")
func NewSystemProbe() SystemProbe { return computerProbe{} }

func (computerProbe) Env(name string) string { return os.Getenv(name) }

// Glob gives no files for a pattern that is not valid.
func (computerProbe) Glob(pattern string) []string {
	files, _ := filepath.Glob(pattern)
	return files
}

func (computerProbe) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

func (computerProbe) Output(ctx context.Context, argv ...string) ([]byte, error) {
	return commandOutput(ctx, argv)
}
