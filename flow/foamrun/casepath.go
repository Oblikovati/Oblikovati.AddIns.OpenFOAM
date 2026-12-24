// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// CheckCasePath refuses a case folder that OpenFOAM or a container engine can
// read in a wrong way. Permitted is an absolute path with ASCII letters, digits,
// and / . _ - and on Windows also a drive and \.
//
// Example: err := foamrun.CheckCasePath("/home/ana/.local/share/oblikovati-flow/S1")
func CheckCasePath(caseDir string) error {
	return checkCasePath(caseDir, runtime.GOOS == "windows")
}

func checkCasePath(caseDir string, windows bool) error {
	rest, separators, start := caseDir, "/", "/"
	if windows {
		rest, separators, start = afterDrive(caseDir), `/\`, `a drive such as C:\`
	}
	refused := func(r rune) bool { return !isASCIILetter(r) && !strings.ContainsRune("0123456789._-"+separators, r) }
	if rest == "" || !strings.ContainsRune(separators, rune(rest[0])) || strings.ContainsFunc(rest, refused) {
		return fmt.Errorf("case folder %s: expected an absolute path that starts with %s and has only ASCII letters, digits, and the characters %s._-",
			caseDir, start, separators)
	}
	return nil
}

// afterDrive gives the path after a drive such as C:, or "" without a drive.
func afterDrive(caseDir string) string {
	if len(caseDir) < 2 || caseDir[1] != ':' || !isASCIILetter(rune(caseDir[0])) {
		return ""
	}
	return caseDir[2:]
}

// rankFolder is the folder of one rank, or of all ranks with collated files.
var rankFolder = regexp.MustCompile(`^processors?\d+(_[\d-]+)?/`)

// CaseRelative changes a place that a program wrote in its log into a path in the
// case with '/'. A native run writes the absolute path below caseDir, a container
// writes a path below CaseMount, and a rank adds its own folder. A place outside the
// case stays absolute. The function is here because the runtime decides how a program
// sees the case folder.
//
// Example: place := foamrun.CaseRelative("/work/processor2/0/U", "/cases/S1") // "0/U"
func CaseRelative(place, caseDir string) string {
	place = path.Clean(filepath.ToSlash(place))
	for _, root := range []string{filepath.ToSlash(caseDir), CaseMount} {
		if rest, inside := strings.CutPrefix(place, root+"/"); inside {
			place = rest
			break
		}
	}
	return rankFolder.ReplaceAllString(place, "")
}

func isASCIILetter(r rune) bool {
	return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}
