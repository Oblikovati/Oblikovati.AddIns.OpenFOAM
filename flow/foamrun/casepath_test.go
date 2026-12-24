// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"runtime"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
)

func TestCasePathWithSpaceIsRefusedByName(t *testing.T) {
	for _, bad := range []string{"/home/Ana Maria/flow", "/home/josé/flow", "/x/a;b", "/x/a:b", "relative/path"} {
		err := foamrun.CheckCasePath(bad)
		if err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("path %q: got %v, want an error that names the path", bad, err)
		}
	}
	good := "/home/ana/.local/share/oblikovati-flow/S1"
	if runtime.GOOS == "windows" {
		good = "C:" + good
	}
	if err := foamrun.CheckCasePath(good); err != nil {
		t.Fatal(err)
	}
}
