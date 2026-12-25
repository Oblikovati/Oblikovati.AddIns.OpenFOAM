// SPDX-License-Identifier: GPL-3.0-or-later

package studybook

import (
	"regexp"
	"strings"

	"oblikovati.org/flow/flow/pipeline"
)

// logText finds the reasons of package pipeline that go on with text of a log, or
// with an error that can quote a line of a log. TestSummaryHasNoTextOfALog runs the
// pipeline, so it fails when these words change there.
var logText = regexp.MustCompile(`(?s)(ended with the exit code -?\d+|stops before its end|` +
	`checkMesh does not accept the mesh|cannot be read): .*`)

const (
	pathChar = `[^\s:;,"'()\[\]]`
	nameChar = `[^\s:;,"'()\[\]/\\]`
)

// absolutePath finds a path of Unix, of Windows, or of a home folder, but not a unit
// such as m3/s or a path in the case such as 0/U. A user name can have spaces, so up
// to two words and a separator after a space are a part of the path. The first group
// is the character before the path.
var absolutePath = regexp.MustCompile(`(^|[\s"'=(\[{:,;])(?:~|[A-Za-z]:)?[/\\]` + pathChar + `+` +
	`(?:(?: ` + nameChar + `+){0,2}[/\\]` + pathChar + `*)*`)

// folderWord is in place of each path.
const folderWord = "(folder)"

// shareableReason removes from the reason of a stage the message of OpenFOAM, the
// text of logs, and the paths.
func shareableReason(stage pipeline.StageReport) string {
	reason := stage.Reason
	if stage.Fatal != nil {
		message, _, _ := strings.Cut(stage.Fatal.Message, "\n")
		reason = strings.TrimSuffix(reason, ": "+message)
	}
	return shareableText(logText.ReplaceAllString(reason, "$1"))
}

// shareableText replaces each path and joins the lines of joined errors.
func shareableText(text string) string {
	// Two paths can have only one character between them, and one pass cannot use it
	// for both.
	for absolutePath.MatchString(text) {
		text = absolutePath.ReplaceAllString(text, "${1}"+folderWord)
	}
	return strings.ReplaceAll(text, "\n", "; ")
}
