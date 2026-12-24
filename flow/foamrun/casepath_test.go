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

func TestCaseRelative(t *testing.T) {
	for place, want := range map[string]string{
		"/work/postProcessing/constant/leakPath.vtp":     "postProcessing/constant/leakPath.vtp",
		"/cases/S1/postProcessing/constant/leakPath.vtp": "postProcessing/constant/leakPath.vtp",
		"/work/constant/leakPath.vtp":                    "constant/leakPath.vtp",
		"/work/processor2/0/U":                           "0/U",
		"processors4_0-1/0/U":                            "0/U",
		"/cases/S1/processor1/../system/controlDict":     "system/controlDict",
		"/cases/S10/0/U":                                 "/cases/S10/0/U",
		"/workshop/0/U":                                  "/workshop/0/U",
	} {
		if got := foamrun.CaseRelative(place, "/cases/S1"); got != want {
			t.Errorf("got %q for %q, want %q", got, place, want)
		}
	}
}
