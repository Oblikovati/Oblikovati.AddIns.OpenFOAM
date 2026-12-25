// SPDX-License-Identifier: GPL-3.0-or-later

package session

import "testing"

// A menu row without work would do nothing, and nobody would know.
func TestEachMenuRowHasWork(t *testing.T) {
	for item, c := range menuCommands {
		if c.work == nil || c.failure == "" {
			t.Errorf("the menu item %q has no work or no text for a failure", item)
		}
	}
	for _, c := range flowCommands {
		if c.work == nil || c.failure == "" {
			t.Errorf("the command %q has no work or no text for a failure", c.id)
		}
	}
}

func TestSizeText(t *testing.T) {
	for bytes, want := range map[int64]string{0: "less than 0.1 MB", 99_999: "less than 0.1 MB", 100_000: "0.1 MB", 12_340_000: "12.3 MB", 2_500_000_000: "2.5 GB"} {
		if got := sizeText(bytes); got != want {
			t.Errorf("%d bytes: got %q, want %q", bytes, got, want)
		}
	}
}

func TestCopyNameIsShortEnough(t *testing.T) {
	long := make([]rune, 80)
	for i := range long {
		long[i] = 'ü'
	}
	if got := len([]rune(copyName(string(long)) + " 9999")); got != 80 {
		t.Errorf("got %d letters with the longest number, want 80", got)
	}
	if got := copyName("Pipe"); got != "Pipe copy" {
		t.Errorf("got %q, want \"Pipe copy\"", got)
	}
}
