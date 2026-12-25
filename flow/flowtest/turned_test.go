// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
)

func TestTurnedPipeIsClosed(t *testing.T) {
	corners := []flowtest.ProfileCorner{{AlongMM: 0, DiameterMM: 10}, {AlongMM: 0, DiameterMM: 14}, {AlongMM: 100, DiameterMM: 14}, {AlongMM: 100, DiameterMM: 10}}
	var faces []flowtest.TurnedFace
	for i, key := range []string{"end-0", "outer", "end-1", "bore"} {
		faces = append(faces, flowtest.TurnedFace{Key: key, Corners: []flowtest.ProfileCorner{corners[i], corners[(i+1)%4]}})
	}
	snap := flowtest.Halved(flowtest.TurnedSnapshot(32, faces...), "end-0")
	if len(snap.Faces) != 5 || snap.Faces[0].Key != "end-0-a" || snap.Faces[1].Key != "end-0-b" {
		t.Fatalf("got the faces %+v, want one of them divided", snap.Faces)
	}
	for p, want := range map[domain.Point]float64{{0.05, 0, 0.006}: 1, {0.05, 0, 0}: 0} {
		if got := domain.WindingNumber(p, snap.Faces); math.Abs(got-want) > 1e-6 {
			t.Errorf("got the winding number %g at %v, want %g", got, p, want)
		}
	}
}
