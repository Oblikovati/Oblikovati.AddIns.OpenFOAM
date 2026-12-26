// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"slices"
	"testing"

	"oblikovati.org/flow/flow/casegen"
)

// A program without its log in the monitor would run without a sign for the user.
func TestLoggedStepsHaveEachStepOfEachRun(t *testing.T) {
	var logged []string
	for _, step := range casegen.LoggedSteps() {
		logged = append(logged, step.Program)
	}
	for _, ranks := range []int{1, 2, 14} {
		for _, step := range casegen.RunSteps(ranks) {
			if !slices.Contains(logged, step.Program) {
				t.Errorf("got the steps %q, want also %s of a run on %d ranks", logged, step.Program, ranks)
			}
		}
	}
}
