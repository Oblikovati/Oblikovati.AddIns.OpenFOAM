// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog_test

import (
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
)

const badMeshLog2606 = `Build  : _481094f-20260618 OPENFOAM=2606 version=2606
Mesh stats 
    points:           25127
    faces:            71301
    internal faces:   67153
    cells:            23124
Checking geometry...
    Mesh non-orthogonality Max: 100.8241387 average: 7.087624667
   *Number of severely non-orthogonal (> 70 degrees) faces: 3.
 ***Number of non-orthogonality errors: 1.
  <<Writing 1 non-orthogonal faces to set nonOrthoFaces
 ***Error in face pyramids: 1 faces are incorrectly oriented.
  <<Writing 1 faces with incorrect orientation to set wrongOrientedFaces
    Max skewness = 2.545581599 OK.

Failed 2 mesh checks.

End
`

const badMeshLog2612 = `Project: /usr/lib/openfoam/openfoam2612
Build  : v2612 OPENFOAM=2612 version=v2612
Mesh stats 
    cells:            23124
Checking geometry...
    Mesh non-orthogonality Max: 100.8241387 average: 7.087624667
 ***Number of non-orthogonality errors: 1.
    Max skewness = 2.545581599 OK.

Failed 2 mesh checks.

End
`

func TestMeshNumbersOfTheLog(t *testing.T) {
	cases := []struct {
		name      string
		log       string
		wantOK    bool
		wantMax   float64
		wantMean  float64
		wantSkew  float64
		wantSev   int
		wantFails int
	}{
		{"v2606 bad mesh", badMeshLog2606, false, 100.8241387, 7.087624667, 2.545581599, 3, 2},
		{"v2612 bad mesh", badMeshLog2612, false, 100.8241387, 7.087624667, 2.545581599, 0, 1},
		{
			"failed skewness",
			"    cells: 100\n    Mesh non-orthogonality Max: 48.9214 average: 7.0759\n" +
				" ***Max skewness = 5.125, 4 highly skew faces detected which may impair the quality of the results\n" +
				"Failed 1 mesh checks.\n",
			false, 48.9214, 7.0759, 5.125, 0, 1,
		},
		{
			"older log without quality numbers",
			"    cells: 500\nMesh OK.\n",
			true, 0, 0, 0, 0, 0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := foamlog.ReadCheckMesh(strings.NewReader(c.log))
			if err != nil {
				t.Fatalf("ReadCheckMesh: %v", err)
			}
			if got.OK != c.wantOK || len(got.FailedChecks) != c.wantFails || got.SevereFaces != c.wantSev {
				t.Errorf("got OK=%v fails=%d severe=%d, want OK=%v fails=%d severe=%d",
					got.OK, len(got.FailedChecks), got.SevereFaces, c.wantOK, c.wantFails, c.wantSev)
			}
			if math.Abs(got.MaxNonOrthogonalityDeg-c.wantMax) > 1e-6 ||
				math.Abs(got.MeanNonOrthogonalityDeg-c.wantMean) > 1e-6 ||
				math.Abs(got.MaxSkewness-c.wantSkew) > 1e-6 {
				t.Errorf("got max=%g mean=%g skew=%g, want max=%g mean=%g skew=%g",
					got.MaxNonOrthogonalityDeg, got.MeanNonOrthogonalityDeg, got.MaxSkewness,
					c.wantMax, c.wantMean, c.wantSkew)
			}
		})
	}
}

func TestBadMeshNumbersAreErrors(t *testing.T) {
	for _, line := range []string{
		"    Mesh non-orthogonality Max: bad average: 7.0\nMesh OK.\n",
		"    Mesh non-orthogonality Max: 40 average: bad\nMesh OK.\n",
		"   *Number of severely non-orthogonal (> 70 degrees) faces: many.\nMesh OK.\n",
		"    Max skewness = bad OK.\nMesh OK.\n",
	} {
		if _, err := foamlog.ReadCheckMesh(strings.NewReader(line)); err == nil {
			t.Errorf("expected error for %q", line)
		}
	}
}
