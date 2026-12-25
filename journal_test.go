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

func TestJournalKeepsTheOtherAttributes(t *testing.T) {
	var log bytes.Buffer
	newJournal(&log).Error("a fault", "stack", "main.go:7 {0x1}", "count", 3)
	if text := log.String(); !strings.Contains(text, "main.go:7 {0x1}") || !strings.Contains(text, `"count":3`) {
		t.Errorf("got the log %s, want the stack and the count", text)
	}
}
