// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
)

func TestUserStoreRoot(t *testing.T) {
	env := map[string]string{"HOME": "/home/ana", "LOCALAPPDATA": "/local"}
	get := func(name string) string { return env[name] }
	for goos, want := range map[string]string{
		"linux":   "/home/ana/.local/share/oblikovati-flow/cases",
		"darwin":  "/home/ana/.oblikovati/flow/cases",
		"windows": "/local/oblikovati-flow/cases",
	} {
		got, err := pipeline.UserStoreRoot(goos, get)
		if err != nil || got != filepath.FromSlash(want) {
			t.Errorf("%s: got %q, %v", goos, got, err)
		}
		if goos != "windows" && runtime.GOOS != "windows" { // the check has the rules of its own system
			if err := foamrun.CheckCasePath(got); err != nil {
				t.Errorf("%s: the default store is refused: %v", goos, err)
			}
		}
	}
	env["XDG_DATA_HOME"] = t.TempDir() // absolute on each system
	if got, err := pipeline.UserStoreRoot("linux", get); err != nil || got != filepath.Join(env["XDG_DATA_HOME"], "oblikovati-flow", "cases") {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := pipeline.UserStoreRoot("linux", func(string) string { return "" }); err == nil || !strings.Contains(err.Error(), "HOME") {
		t.Errorf("got %v, want an error that names HOME", err)
	}
}
