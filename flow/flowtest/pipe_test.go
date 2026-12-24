// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"fmt"
	"math"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// polygonArea is the area of a regular polygon with its corners on a circle.
func polygonArea(diameterM float64, segments int) float64 {
	return float64(segments) / 8 * diameterM * diameterM * math.Sin(2*math.Pi/float64(segments))
}

func TestPipeFacetsAreClosedAndPointOutward(t *testing.T) {
	want := 0.1 * (polygonArea(0.014, 64) - polygonArea(0.010, 64))
	checkSolid(t, flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), []string{"bore", "outer", "end-0", "end-1"}, want)
}

func TestFluidCylinderFacetsAreClosedAndPointOutward(t *testing.T) {
	want := 0.1 * polygonArea(0.010, 64)
	checkSolid(t, flowtest.FluidCylinder(0.010, 0.100, 64), []string{"side", "end-0", "end-1"}, want)
}

// checkSolid joins all faces to one. A closed solid then has no boundary loop,
// and facets that point outward give a positive volume.
func checkSolid(t *testing.T, snap domain.Snapshot, keys []string, volume float64) {
	t.Helper()
	var solid domain.Face
	for i, f := range snap.Faces {
		if f.Key != keys[i] {
			t.Fatalf("face %d has the key %q, want %q", i, f.Key, keys[i])
		}
		solid = joined(solid, f)
	}
	if loops, err := domain.BoundaryLoops(solid); err != nil || len(loops) != 0 {
		t.Fatalf("got %d loops, %v; want a closed solid", len(loops), err)
	}
	if got := signedVolume(solid); math.Abs(got-volume) > 1e-9*volume {
		t.Fatalf("volume %g, want %g", got, volume)
	}
}

func joined(a, b domain.Face) domain.Face {
	offset := len(a.Vertices)
	a.Vertices = append(a.Vertices, b.Vertices...)
	for _, c := range b.Triangles {
		a.Triangles = append(a.Triangles, [3]int{c[0] + offset, c[1] + offset, c[2] + offset})
	}
	return a
}

func signedVolume(f domain.Face) float64 {
	sum := 0.0
	for _, c := range f.Triangles {
		p, q, r := f.Vertices[c[0]], f.Vertices[c[1]], f.Vertices[c[2]]
		sum += p[0]*(q[1]*r[2]-q[2]*r[1]) + p[1]*(q[2]*r[0]-q[0]*r[2]) + p[2]*(q[0]*r[1]-q[1]*r[0])
	}
	return sum / 6
}

func TestPipeStudyIsReady(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	s := flowtest.PipeStudy(snap)
	if findings := study.Check(s); len(findings) != 0 {
		t.Fatalf("got the findings %v, want none", findings)
	}
	for i, f := range snap.Faces {
		if want := (study.PatchBinding{Patch: study.PatchID(fmt.Sprintf("F%04d", i+1)), FaceKey: f.Key}); s.Faces[i] != want {
			t.Errorf("binding %d is %v, want %v", i, s.Faces[i], want)
		}
	}
	for i, id := range []string{"inlet", "outlet"} {
		if c := s.Conditions[i]; c.ID != id || c.Patch != s.Openings[i].Patch {
			t.Errorf("condition %d is %q on %s, want %q on %s", i, c.ID, c.Patch, id, s.Openings[i].Patch)
		}
	}
}

func TestPipeInputIsNewInEachCall(t *testing.T) {
	in := flowtest.PipeInput()
	if len(in.Surface.Regions) != 6 || in.Ranks != 4 || in.Study.Conditions[0].ID != "inlet" || in.Study.Conditions[1].ID != "outlet" {
		t.Fatalf("got %d regions, %d ranks, and the conditions %v, want 6, 4, and inlet and outlet", len(in.Surface.Regions), in.Ranks, in.Study.Conditions)
	}
	in.Study.Conditions[0].ID, in.Surface.Regions[0].Patch = "changed", "changed"
	if again := flowtest.PipeInput(); again.Study.Conditions[0].ID != "inlet" || again.Surface.Regions[0].Patch != "F0001" {
		t.Fatal("a change of one input is in the next one")
	}
}

// The mean velocity in a round bore of 10 mm is 2 mm/s, so the Reynolds number
// is 20 and the flow is laminar.
func TestPipeStudyHasAReynoldsNumberOf20(t *testing.T) {
	s := flowtest.PipeStudy(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
	flow, err := s.Conditions[0].Value.In(study.VolumeFlow)
	if err != nil {
		t.Fatal(err)
	}
	reynolds := flow / (math.Pi / 4 * 0.010 * 0.010) * 0.010 / s.Fluid.KinematicViscosityM2S
	if math.Abs(reynolds-20) > 1e-6 {
		t.Fatalf("Reynolds number %g, want 20", reynolds)
	}
}
