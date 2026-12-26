// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func wallSamples(patches ...study.PatchID) casegen.SampleRequest {
	return casegen.SampleRequest{Patches: []casegen.PatchSample{{Name: flowtest.PipeWalls, Patches: patches}}, Fields: []string{"p"}}
}

// The outer wall of the pipe, F0002, has no face in the mesh. It is no fault.
func TestAllWallsAreThoseInTheFluid(t *testing.T) {
	pipe := solvedPipe(t, 1)
	samples, err := pipe.engine.TakeSamples(context.Background(), pipe.study, wallSamples())
	if err != nil {
		t.Fatal(err)
	}
	request, err := os.ReadFile(pipe.caseFile("system/" + strings.Split(samples.Files[flowtest.PipeWalls], "/")[1]))
	if err != nil || !strings.Contains(string(request), "patches (F0001);") {
		t.Errorf("got the request %s and the error %v, want only the bore F0001", request, err)
	}
	if got := samples.Shapes[flowtest.PipeWalls]; len(got.Triangles) == 0 || samples.Outcome != pipeline.Complete {
		t.Errorf("got %d triangles and the outcome %s, want a surface that is Complete", len(got.Triangles), samples.Outcome)
	}
}

func TestSampleRefusesAWallOutsideTheFluid(t *testing.T) {
	pipe := solvedPipe(t, 1)
	pipe.expectSampleRefusal(t, wallSamples("F0002"), `"F0002"`)
}

func TestWallsWithoutASurfaceAreAnError(t *testing.T) {
	for name, change := range map[string]func(*scriptedPipe){
		"no file":     func(p *scriptedPipe) { p.runner.Scripts["postProcess"] = flowtest.SampleScript(nil, nil, nil) },
		"no triangle": func(p *scriptedPipe) { p.replaceSamples(t, "*/87/patch_walls.vtp", flowtest.TracksFile(1)) },
	} {
		pipe := solvedPipe(t, 1)
		change(pipe)
		if _, err := pipe.engine.Sample(context.Background(), "S1", wallSamples()); err == nil || !strings.Contains(err.Error(), `patches "walls"`) {
			t.Errorf("%s: got the error %v, want one that names the sample", name, err)
		}
	}
}

func TestWallsWithAValueThatIsNoNumberAreAnError(t *testing.T) {
	pipe := solvedPipe(t, 1)
	pipe.replaceSamples(t, "*/87/patch_walls.vtp", strings.Replace(flowtest.PlaneFile(), fmt.Sprint(flowtest.PipeInletPressure/2), "nan", 1))
	if _, err := pipe.engine.Sample(context.Background(), "S1", wallSamples()); err == nil || !strings.Contains(err.Error(), "NaN") {
		t.Errorf("got the error %v, want one with NaN", err)
	}
}

func TestShearSampleChangesNoTimeFolder(t *testing.T) {
	pipe := solvedPipe(t, 4)
	before, beforeCmds := pipe.caseTree(t), len(pipe.runner.Commands())
	req := casegen.SampleRequest{
		Patches: []casegen.PatchSample{{Name: flowtest.PipeWalls}},
		Fields:  []string{casegen.FieldShear},
	}
	samples, err := pipe.engine.TakeSamples(context.Background(), pipe.study, req)
	if err != nil || samples.Outcome != pipeline.Complete {
		t.Fatalf("got %+v and the error %v, want Complete", samples, err)
	}
	started := pipe.runner.Commands()[beforeCmds:]
	if len(started) != 1 || !strings.HasPrefix(started[0], "simpleFoam -postProcess -dict system/flowSample_") ||
		!strings.Contains(started[0], " -fields (p U phi) -latestTime") {
		t.Fatalf("got the commands %q, want simpleFoam -postProcess on one rank", started)
	}
	mag, err := samples.Shapes[flowtest.PipeWalls].Magnitude(casegen.FieldShear)
	if err != nil || len(mag.Values) == 0 || mag.Values[0] != flowtest.PipeWallShear {
		t.Errorf("got shear %v and error %v, want %g", mag.Values, err, flowtest.PipeWallShear)
	}
	checkOnlySampleFilesAdded(t, before, pipe.caseTree(t))
}
