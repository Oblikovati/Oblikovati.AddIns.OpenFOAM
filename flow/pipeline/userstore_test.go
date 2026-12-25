// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"path/filepath"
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
		if goos != "windows" { // a test on Unix cannot judge a drive path
			if err := foamrun.CheckCasePath(got); err != nil {
				t.Errorf("%s: the default store is refused: %v", goos, err)
			}
		}
	}
	env["XDG_DATA_HOME"] = "/data"
	if got, err := pipeline.UserStoreRoot("linux", get); err != nil || got != filepath.FromSlash("/data/oblikovati-flow/cases") {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := pipeline.UserStoreRoot("linux", func(string) string { return "" }); err == nil || !strings.Contains(err.Error(), "HOME") {
		t.Errorf("got %v, want an error that names HOME", err)
	}
}
