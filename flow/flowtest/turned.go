// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest

import (
	"slices"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// ProfileCorner is a corner of the outline of a turned part, in millimetres: its place along
// the x axis and its diameter.
type ProfileCorner struct{ AlongMM, DiameterMM float64 }

// TurnedFace is one CAD face of a turned part. It goes through its corners, and the solid is at
// the right side of this path when x goes to the right and the diameter goes up.
type TurnedFace struct {
	Key     string
	Corners []ProfileCorner
}

// TurnedSnapshot turns an outline around the x axis. The circles are regular polygons with
// segments corners. A diameter of 0 is a point on the axis.
//
//	snap := flowtest.TurnedSnapshot(64, flowtest.TurnedFace{Key: "bore", Corners: []flowtest.ProfileCorner{{100, 10}, {0, 10}}})
func TurnedSnapshot(segments int, faces ...TurnedFace) domain.Snapshot {
	snap := domain.Snapshot{BodyKey: "turned"}
	for _, f := range faces {
		rings := make([][]domain.Point, len(f.Corners))
		for i, c := range f.Corners {
			rings[i] = ring(c.DiameterMM/1000, c.AlongMM/1000, segments)
		}
		snap.Faces = append(snap.Faces, strip(f.Key, rings...))
	}
	return snap
}

// Halved divides faces into two CAD faces, "<key>-a" and "<key>-b", as a CAD program does at a
// seam or where two features meet. It is for faces of this package that are one ring wide.
//
//	snap := flowtest.Halved(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), "end-0", "end-1")
func Halved(snap domain.Snapshot, keys ...string) domain.Snapshot {
	var faces []domain.Face
	for _, f := range snap.Faces {
		if !slices.Contains(keys, f.Key) {
			faces = append(faces, f)
			continue
		}
		middle := len(f.Triangles) / 2
		faces = append(faces,
			domain.Face{Key: f.Key + "-a", Vertices: f.Vertices, Triangles: f.Triangles[:middle]},
			domain.Face{Key: f.Key + "-b", Vertices: f.Vertices, Triangles: f.Triangles[middle:]})
	}
	snap.Faces = faces
	return snap
}

// BoreStudy is a PipeStudy whose openings are the two ends of the face "bore". A pipe with
// divided end faces needs it, because no face has the hole there.
//
//	s := flowtest.BoreStudy(snap)
func BoreStudy(snap domain.Snapshot) study.Study {
	s := PipeStudy(snap)
	for end := range s.Openings { // the ends have equal sizes, so the one with the lower x is loop 0
		s.Openings[end].FaceKey, s.Openings[end].Loop = "bore", end
	}
	return s
}
