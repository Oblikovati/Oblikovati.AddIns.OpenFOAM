// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"math"

	"oblikovati.org/flow/flow/domain"
)

// checkPlaneNearOpenings refuses a plane that stays within one cell of an opening
// over all of the opening. The faces of the mesh are not exactly in the opening, so
// such a plane is partly outside the fluid, and OpenFOAM gives a part of the section
// without a message: 24 to 61 % of the area in the opening of a pipe, 96 % at 0.001
// cells from it, and all of it from 0.1 cells (v2512).
//
// One rule has the distance and the angle: the corners of a flat opening are its
// points that are farthest from the plane. A plane with a larger angle leaves the
// band of one cell in the opening. It then cuts the fluid correctly, and is permitted.
func checkPlaneNearOpenings(p PlaneSample, mesh SampledMesh) error {
	if !(mesh.SurfaceCellM > 0) || math.IsInf(mesh.SurfaceCellM, 0) {
		return fmt.Errorf("the solved case has a surface cell of %g m, expected a length above 0: run the study again", mesh.SurfaceCellM)
	}
	if err := checkPlaneBounds(p, mesh); err != nil {
		return err
	}
	for _, id := range mesh.openingIDs() {
		corners := mesh.Openings[id].Corners
		if len(corners) == 0 {
			return fmt.Errorf("the opening %s has 0 corners, expected those of its surface", id)
		}
		if farthest(corners, p) < mesh.SurfaceCellM && planeTouchesOpening(p, corners, mesh.SurfaceCellM) {
			return fmt.Errorf("plane %q with the origin %v m and the normal %v is in the opening %s or less than one cell (%.3g m) from it, expected a plane that is farther inside the fluid",
				p.Name, p.Origin, p.Normal, id, mesh.SurfaceCellM)
		}
	}
	return nil
}

func farthest(corners []domain.Point, p PlaneSample) float64 {
	distance := 0.0
	for _, corner := range corners {
		distance = max(distance, domain.PlaneDistance(corner, p.Origin, direction(p.Normal)))
	}
	return distance
}
