// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"errors"
	"slices"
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

// The export writes these steps into its Allrun file.
func TestPipelineRunsTheStepsOfTheCase(t *testing.T) {
	for _, ranks := range []int{1, 4} {
		p := newScriptedPipe(t, ranks)
		p.run(t, context.Background(), ranks)
		var want []string
		for _, step := range casegen.RunSteps(ranks) {
			want = append(want, step.Program)
		}
		var got []string
		for _, line := range p.runner.Commands() {
			words := strings.Fields(line)
			if words[0] == "mpirun" {
				words = words[3:]
			}
			got = append(got, words[0])
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%d ranks: got %q, want %q", ranks, got, want)
		}
	}
}
