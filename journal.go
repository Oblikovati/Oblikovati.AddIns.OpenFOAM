// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"io"
	"log/slog"
	"regexp"
	"strings"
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

// jsonNumber is a value that the JSON decoder did not accept.
var jsonNumber = regexp.MustCompile(`(cannot unmarshal number )\S+`)

// guardedFault is an error whose text can have names and values of the user in it. LogText is
// the text for the log.
type guardedFault interface {
	error
	LogText() string
}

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
	text := quotedText.ReplaceAllLiteralString(guardedText(fault, fault.Error()), `"…"`)
	text = jsonNumber.ReplaceAllString(text, "$1…")
	text = markedText.ReplaceAllLiteralString(text, "`…`")
	text = echoedValue.ReplaceAllLiteralString(text, "…")
	if letters := []rune(text); len(letters) > maxFault {
		return string(letters[:maxFault]) + "…"
	}
	return text
}

// guardedText replaces the text of each guarded fault in an error. The errors around it, which
// are sentences of Flow, stay.
func guardedText(fault error, text string) string {
	if guarded, found := fault.(guardedFault); found { //nolint:errorlint // the switch below goes through the chain
		return strings.ReplaceAll(text, guarded.Error(), guarded.LogText())
	}
	switch around := fault.(type) { //nolint:errorlint // it needs each branch of a joined error
	case interface{ Unwrap() error }:
		return guardedText(around.Unwrap(), text)
	case interface{ Unwrap() []error }:
		for _, one := range around.Unwrap() {
			text = guardedText(one, text)
		}
	}
	return text
}
