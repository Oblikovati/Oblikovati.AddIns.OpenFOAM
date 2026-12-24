// SPDX-License-Identifier: GPL-3.0-or-later

package foamdict_test

import (
	"testing"

	"oblikovati.org/flow/flow/foamdict"
)

func TestCommentIsOneLineEach(t *testing.T) {
	got, err := foamdict.Comment("Reference pressure: 2e5 Pa", "Density: 998.2 kg/m3")
	if want := "// Reference pressure: 2e5 Pa\n// Density: 998.2 kg/m3\n"; err != nil || string(got) != want {
		t.Fatalf("got %q and the error %v, want %q", got, err, want)
	}
}

// A line end, or a backslash before it, would put the next text into the dictionary.
func TestCommentRefusesTextThatLeavesTheLine(t *testing.T) {
	for _, bad := range []string{"a\nb 1;", "a\rb", "a\\", "\xff"} {
		if got, err := foamdict.Comment("good", bad); err == nil {
			t.Errorf("got %q for %q, want an error", got, bad)
		}
	}
}
