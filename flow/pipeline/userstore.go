// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"fmt"
	"path/filepath"
)

// UserStoreRoot is the case store in the data folder of the user (ADR-0011). The add-in and
// the command line use the same one. The data folder of macOS, "Library/Application
// Support", has a space, which OpenFOAM cannot use.
//
//	root, err := pipeline.UserStoreRoot(runtime.GOOS, os.Getenv)
func UserStoreRoot(goos string, env func(string) string) (string, error) {
	name, below := "HOME", ".local/share/oblikovati-flow"
	switch goos {
	case "windows":
		name, below = "LOCALAPPDATA", "oblikovati-flow"
	case "darwin":
		below = ".oblikovati/flow"
	default:
		if data := env("XDG_DATA_HOME"); filepath.IsAbs(data) {
			name, below = "XDG_DATA_HOME", "oblikovati-flow"
		}
	}
	base := env(name)
	if base == "" {
		return "", fmt.Errorf("the variable %s is %q, expected the folder of the user", name, base)
	}
	return filepath.Join(base, filepath.FromSlash(below), "cases"), nil
}
