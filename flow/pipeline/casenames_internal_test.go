// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
)

// A log can have each text after "file:", also one without a separator. Only the names of files
// that the case has or can have are permitted in a reason, because the document keeps it.
func TestFileOfTheCase(t *testing.T) {
	for place, want := range map[string]string{
		"0/U":                             "0/U",
		"0/U/boundaryField/L0001":         "0/U",
		"system/controlDict/endTime":      "system/controlDict",
		"87/p":                            "87/p",
		"0.5/phi":                         "0.5/phi",
		"87/uniform/time":                 "87/uniform/time",
		"constant/polyMesh/boundary":      "constant/polyMesh/boundary",
		"constant/polyMesh/faces/3":       "constant/polyMesh/faces",
		"constant/polyMesh/secret":        "",
		"system/secret":                   "",
		"system":                          "",
		"secret-of-ana":                   "",
		"home/ana/secret":                 "",
		"87/secret":                       "",
		"secret/0/U":                      "",
		"../0/U":                          "",
		"/other/0/U":                      "",
		"postProcessing/leakPath.vtp":     "",
		"postProcessing/constant/ana.vtp": "",
		"":                                "",
	} {
		if got := caseFileOf(place, judgedCase.Files); got != want {
			t.Errorf("got the file %q for %q, want %q", got, place, want)
		}
	}
}

func TestReasonNamesOnlyAFileOfTheCase(t *testing.T) {
	const fatal = "--> FOAM FATAL IO ERROR: (openfoam-2612)\nBad entry\n\nfile: %s at line 12.\n\n    From x\n"
	for place, want := range map[string]struct{ reason, detail string }{
		"secret-of-ana":                 {"checkMesh ends with FATAL IO ERROR", "in secret-of-ana: Bad entry"},
		"/work/0/U":                     {"checkMesh ends with FATAL IO ERROR in 0/U", "Bad entry"},
		"/work/0/U/boundaryField/L0001": {"checkMesh ends with FATAL IO ERROR in 0/U", "in 0/U/boundaryField/L0001: Bad entry"},
	} {
		got := judgeText(t, strings.Replace(fatal, "%s", place, 1), foamrun.Exit{Code: 1})
		if got.Reason != want.reason || got.Detail != want.detail {
			t.Errorf("%s: got the reason %q and the detail %q, want %q and %q", place, got.Reason, got.Detail, want.reason, want.detail)
		}
	}
}
