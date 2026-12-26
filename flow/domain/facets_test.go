// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
)

func TestFromCentimetresGivesMetresAndKeepsTheInput(t *testing.T) {
	host := []domain.Face{{Key: "a", Vertices: []domain.Point{{1, 2, 3}}, Triangles: [][3]int{{0, 0, 0}}}}
	snap := domain.FromCentimetres("body", host)
	host[0].Triangles[0] = [3]int{9, 9, 9}
	if snap.BodyKey != "body" || snap.Faces[0].Key != "a" {
		t.Fatalf("got the keys %q and %q", snap.BodyKey, snap.Faces[0].Key)
	}
	if got, want := snap.Faces[0].Vertices[0], (domain.Point{0.01, 0.02, 0.03}); got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
	if snap.Faces[0].Triangles[0] != [3]int{} || host[0].Vertices[0] != (domain.Point{1, 2, 3}) {
		t.Fatal("the snapshot and the host facets share memory")
	}
}

// The origin of an axis is a place, and its direction has no unit.
func TestFromCentimetresConvertsTheOriginOfTheAxis(t *testing.T) {
	host := []domain.Face{{Key: "bore", Axis: &domain.Axis{Origin: domain.Point{1, 2, 3}, Direction: domain.Point{0, 0, 1}}}, {Key: "end"}}
	snap := domain.FromCentimetres("body", host)
	host[0].Axis.Origin = domain.Point{9, 9, 9}
	want := domain.Axis{Origin: domain.Point{0.01, 0.02, 0.03}, Direction: domain.Point{0, 0, 1}}
	if got := snap.Faces[0].Axis; got == nil || *got != want {
		t.Errorf("got the axis %v, want %v", got, want)
	}
	if got := snap.Faces[1].Axis; got != nil {
		t.Errorf("got the axis %v for a plane face, want none", got)
	}
}

// The second polygon has an angle above 180 degrees, as a mesh face at a small face can.
func TestPolygonArea(t *testing.T) {
	for _, c := range []struct {
		corners []domain.Point
		want    float64
	}{
		{[]domain.Point{{0, 0, 3}, {2, 0, 3}, {2, 1, 3}, {0, 1, 3}}, 2},
		{[]domain.Point{{0, 0, 0}, {0, 2, 0}, {0, 2, 2}, {0, 1, 2}, {0, 1, 1}, {0, 0, 1}}, 3},
		{[]domain.Point{{0, 0, 0}, {1, 0, 0}}, 0},
	} {
		if got := domain.PolygonArea(c.corners); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("got the area %g of %v, want %g", got, c.corners, c.want)
		}
	}
}

func TestAreaOfAFace(t *testing.T) {
	end := faceByKey(t, flowtest.FluidCylinder(0.010, 0.1, 64), "end-0")
	if got, want := domain.Area(end), regularPolygonArea(0.005, 64); math.Abs(got-want) > 1e-12 {
		t.Fatalf("area %g, want %g", got, want)
	}
}

func TestFacetsThatAreNotValidHaveNoSize(t *testing.T) {
	face := domain.Face{Key: "index", Vertices: []domain.Point{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}, Triangles: [][3]int{{0, 1, 2}, {0, 1, 3}}}
	if area, diameter := domain.Area(face), domain.HydraulicDiameter(face); area != 0 || diameter != 0 {
		t.Fatalf("got the area %g and the diameter %g, want 0 and 0", area, diameter)
	}
}

func TestFingerprintChangesOnlyWithGeometry(t *testing.T) {
	first := flowtest.PipeSnapshot(0.010, 0.014, 0.1, 16).Fingerprint()
	if same := flowtest.PipeSnapshot(0.010, 0.014, 0.1, 16).Fingerprint(); same != first || len(first) != 64 {
		t.Fatalf("got %q and %q for equal snapshots", first, same)
	}
	changes := map[string]func(*domain.Snapshot){
		"vertex moved by 1 um": func(s *domain.Snapshot) { s.Faces[2].Vertices[3][1] += 1e-6 },
		"other triangle":       func(s *domain.Snapshot) { s.Faces[0].Triangles[0][0] = 7 },
		"other face key":       func(s *domain.Snapshot) { s.Faces[0].Key = "bore2" },
		"other body key":       func(s *domain.Snapshot) { s.BodyKey += "2" },
	}
	for name, change := range changes {
		snap := flowtest.PipeSnapshot(0.010, 0.014, 0.1, 16)
		change(&snap)
		if snap.Fingerprint() == first {
			t.Errorf("%s: the digest did not change", name)
		}
	}
}

// A result does not become stale when the host gives an axis for the same facets.
func TestFingerprintIgnoresTheAxis(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.1, 16)
	first := snap.Fingerprint()
	snap.Faces[0].Axis = &domain.Axis{Direction: domain.Point{1, 0, 0}}
	if got := snap.Fingerprint(); got != first {
		t.Fatalf("got %s with an axis, want %s", got, first)
	}
}

// The host does not promise an order of the faces, and -0 is the same place as 0.
func TestFingerprintIgnoresFaceOrderAndNegativeZero(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.1, 16)
	first := snap.Fingerprint()
	snap.Faces[0], snap.Faces[3] = snap.Faces[3], snap.Faces[0]
	end := faceByKey(t, snap, "end-0")
	end.Vertices[0][0] = math.Copysign(0, -1)
	if got := snap.Fingerprint(); got != first {
		t.Fatalf("got %s, want %s", got, first)
	}
}
