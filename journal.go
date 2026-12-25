// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"io"
	"log/slog"
	"regexp"
)

// maxFault is the longest text of an error in the log, in characters.
const maxFault = 300

// quotedText is a text in quotes, also one without an end. echoedValue is the start of a list
// or an object. The host and the API module repeat parts of a request or a reply so.
var (
	quotedText  = regexp.MustCompile(`"(?:\\.|[^"\\])*(?:"|$)`)
	markedText  = regexp.MustCompile("`[^`]*(?:`|$)")
	echoedValue = regexp.MustCompile(`(?s)[\[{].*`)
)

// newJournal writes one JSON object for each line. This is the only place that makes a log, so
// each error in it goes through faultText.
func newJournal(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if fault, isError := a.Value.Any().(error); isError {
			a.Value = slog.StringValue(faultText(fault))
		}
		return a
	}}))
}

// faultText keeps the method, the reason, and the expected form of an error, and removes what
// can be the text of a study.
func faultText(fault error) string {
	text := quotedText.ReplaceAllLiteralString(fault.Error(), `"…"`)
	text = markedText.ReplaceAllLiteralString(text, "`…`")
	text = echoedValue.ReplaceAllLiteralString(text, "…")
	if letters := []rune(text); len(letters) > maxFault {
		return string(letters[:maxFault]) + "…"
	}
	return text
}
