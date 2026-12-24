// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"fmt"
	"runtime"
	"strings"
)

// CheckCasePath refuses a case folder that OpenFOAM or a container engine can
// read in a wrong way. Permitted is an absolute path with ASCII letters, digits,
// and / . _ - and on Windows also a drive and \.
//
// Example: err := foamrun.CheckCasePath("/home/ana/.local/share/oblikovati-flow/S1")
func CheckCasePath(path string) error {
	return checkCasePath(path, runtime.GOOS == "windows")
}

func checkCasePath(path string, windows bool) error {
	rest, separators, start := path, "/", "/"
	if windows {
		rest, separators, start = afterDrive(path), `/\`, `a drive such as C:\`
	}
	refused := func(r rune) bool { return !isASCIILetter(r) && !strings.ContainsRune("0123456789._-"+separators, r) }
	if rest == "" || !strings.ContainsRune(separators, rune(rest[0])) || strings.ContainsFunc(rest, refused) {
		return fmt.Errorf("case folder %s: expected an absolute path that starts with %s and has only ASCII letters, digits, and the characters %s._-",
			path, start, separators)
	}
	return nil
}

// afterDrive gives the path after a drive such as C:, or "" without a drive.
func afterDrive(path string) string {
	if len(path) < 2 || path[1] != ':' || !isASCIILetter(rune(path[0])) {
		return ""
	}
	return path[2:]
}

func isASCIILetter(r rune) bool {
	return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}
