// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/pipeline"
)

func TestStudyThatIsNotReadyIsNamed(t *testing.T) {
	p := newScriptedPipe(t, 1)
	p.study.Conditions = p.study.Conditions[:1]
	_, err := p.engine.Run(context.Background(), p.study, p.snap, 1)
	var notReady pipeline.NotReadyError
	if !errors.As(err, &notReady) || errors.Unwrap(err) == nil || !strings.Contains(err.Error(), "pressure.noReference") {
		t.Fatalf("got %v, want a NotReadyError with the finding", err)
	}
	if len(p.runner.Commands()) != 0 {
		t.Fatalf("got the programs %q", p.runner.Commands())
	}
}

// commandOf is the command line of a step with its arguments, and with mpirun
// for a parallel step on more than one rank.
func commandOf(step casegen.Step, ranks int) string {
	words := []string{step.Program}
	if step.Parallel && ranks > 1 {
		words = []string{"mpirun", "-np", strconv.Itoa(ranks), step.Program, "-parallel"}
	}
	return strings.Join(append(words, step.Args...), " ")
}

// The export writes these steps into its Allrun file.
func TestPipelineRunsTheStepsOfTheCase(t *testing.T) {
	for _, ranks := range []int{1, 4} {
		p := newScriptedPipe(t, ranks)
		p.run(t, context.Background(), ranks)
		var want []string
		for _, step := range casegen.RunSteps(ranks) {
			want = append(want, commandOf(step, ranks))
		}
		if got := p.runner.Commands(); !slices.Equal(got, want) {
			t.Fatalf("%d ranks: got %q, want %q", ranks, got, want)
		}
	}
}
