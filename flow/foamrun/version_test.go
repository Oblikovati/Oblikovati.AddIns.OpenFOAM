// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
)

func TestParseAPIInfo(t *testing.T) {
	got, err := foamrun.ParseAPIInfo([]byte("api=2512\npatch=3\n"))
	if err != nil || got != (foamrun.Version{API: 2512, Patch: 3}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseAPIInfoRefusesOtherLines(t *testing.T) {
	for _, text := range []string{"", "api=x", "api=2612\n", "patch=0\n", "api=0\npatch=0",
		"api=2612\npatch=-1", "api=2612\npatch=0\nbuild=abc", "api=2612\napi=2606\npatch=0"} {
		_, err := foamrun.ParseAPIInfo([]byte(text))
		if err == nil || !strings.Contains(err.Error(), strconv.Quote(text)) {
			t.Errorf("text %q: got %v, want an error with the text", text, err)
		}
	}
}

func TestWindow(t *testing.T) {
	for _, api := range []int{2606, 2612} {
		if err := foamrun.TestedWindow.Accept(foamrun.Version{API: api}); err != nil {
			t.Errorf("version %d: %v", api, err)
		}
	}
	err := foamrun.TestedWindow.Accept(foamrun.Version{API: 2512})
	if err == nil || !strings.Contains(err.Error(), "2512") || !strings.Contains(err.Error(), "2606, 2612") {
		t.Fatalf("got %v, want an error that names 2512 and 2606, 2612", err)
	}
}
