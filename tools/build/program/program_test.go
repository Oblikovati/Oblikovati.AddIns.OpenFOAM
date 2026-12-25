// SPDX-License-Identifier: GPL-3.0-or-later

package program_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/program"
)

// asChild makes the test binary the program that the tests start.
const asChild = "FLOW_BUILD_CHILD"

func TestMain(m *testing.M) {
	if os.Getenv(asChild) == "" {
		os.Exit(m.Run())
	}
	fmt.Print("the answer")
	fmt.Fprint(os.Stderr, strings.Repeat("old ", 1000)+"the reason")
	if os.Args[1] == "fail" {
		os.Exit(3)
	}
}

func child(argument string) program.Command {
	return program.Command{Environment: []string{asChild + "=secret-value"}, Argv: []string{os.Args[0], argument}}
}

func TestOutputIsTheStandardOutput(t *testing.T) {
	got, err := program.System{}.Output(context.Background(), child("work"))
	if err != nil || got != "the answer" {
		t.Errorf("got %q, %v, want only the standard output", got, err)
	}
}

func TestAnErrorHasTheCommandAndTheReason(t *testing.T) {
	_, err := program.System{}.Output(context.Background(), child("fail"))
	if err == nil {
		t.Fatal("got no error for the exit code 3")
	}
	text := err.Error()
	for _, part := range []string{" fail: ", "3", "the reason"} {
		if !strings.Contains(text, part) {
			t.Errorf("got the error %q, want %q in it", text, part)
		}
	}
	if len(text) > 2500 || strings.Contains(text, "secret-value") {
		t.Errorf("got an error of %d bytes, want a short one without the variables: %s", len(text), text)
	}
}

func TestShowWritesBothOutputs(t *testing.T) {
	var shown strings.Builder
	err := program.System{Shown: &shown}.Show(context.Background(), child("fail"))
	if err == nil || !strings.Contains(shown.String(), "the answer") || !strings.Contains(shown.String(), "the reason") {
		t.Errorf("got the error %v and the text %q, want both outputs and an error", err, shown.String())
	}
}

func TestACommandWithoutAProgramIsRefused(t *testing.T) {
	if _, err := (program.System{}).Output(context.Background(), program.Command{}); err == nil {
		t.Error("Output: got no error")
	}
	if err := (program.System{}).Show(context.Background(), program.Command{}); err == nil {
		t.Error("Show: got no error")
	}
}
