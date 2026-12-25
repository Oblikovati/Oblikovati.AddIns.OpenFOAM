// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The host and the API module repeat a part of the request or of the reply in some errors,
// and these can be a study.
func TestJournalKeepsTheTextOfTheUserOut(t *testing.T) {
	for text, want := range map[string]string{
		`browser.deletePane: no answer of the host`:                                        `browser.deletePane: no answer of the host`,
		`attributes.set: invalid type: string "Secret \"pump\"", expected u64 at column 7`: `attributes.set: invalid type: string "…", expected u64 at column 7`,
		"attributes.set: unknown field `Secret`, expected `value`":                         "attributes.set: unknown field `…`, expected `…`",
		`client: unmarshal response "{\"name\":\"Secret\"}": unexpected end`:               `client: unmarshal response "…": unexpected end`,
		`attributes.set: "Secret text without an end`:                                      `attributes.set: "…"`,
		`ui.setContextMenu: items=[Item { label: Secret }]: expected a label`:              `ui.setContextMenu: items=…`,
		`attributes.set: value={name: Secret}`:                                             `attributes.set: value=…`,
		"attributes.set: " + strings.Repeat("ü", 1000):                                     "attributes.set: " + strings.Repeat("ü", 284) + "…",
	} {
		var log bytes.Buffer
		newJournal(&log).Error("a fault", "error", fmt.Errorf("%w", errors.New(text)))
		var line struct{ Error string }
		if err := json.Unmarshal(log.Bytes(), &line); err != nil || line.Error != want {
			t.Errorf("got the error %q (%v), want %q", line.Error, err, want)
		}
	}
}

// refusal is an error that has a text for the log.
type refusal struct{ error }

func (refusal) LogText() string { return "attributes.set: refused" }

// The host does not put each name in quotes, so its text does not go to the log.
func TestJournalTakesTheTextForTheLog(t *testing.T) {
	fault := refusal{errors.New("the label Secret pump of 42 mm is not valid")}
	for want, err := range map[string]error{
		"attributes.set: refused":                                           fault,
		"cannot save: attributes.set: refused":                              fmt.Errorf("cannot save: %w", fault),
		"attributes.set: refused\nno answer":                                errors.Join(fault, errors.New("no answer")),
		"client: json: cannot unmarshal number … into Go value of type int": errors.New("client: json: cannot unmarshal number 42.5e3 into Go value of type int"),
	} {
		if got := faultText(err); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestJournalKeepsTheOtherAttributes(t *testing.T) {
	var log bytes.Buffer
	newJournal(&log).Error("a fault", "stack", "main.go:7 {0x1}", "count", 3)
	if text := log.String(); !strings.Contains(text, "main.go:7 {0x1}") || !strings.Contains(text, `"count":3`) {
		t.Errorf("got the log %s, want the stack and the count", text)
	}
}
