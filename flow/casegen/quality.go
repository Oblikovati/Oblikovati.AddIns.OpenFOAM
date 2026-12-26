// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import "oblikovati.org/flow/flow/foamdict"

// MinimumCellVolume is the smallest permitted volume in m³ for cells with an edge
// of cellM. A fixed limit, for example 1e-13 m³, is larger than a complete cell of
// a small part, and the mesher then refuses each correct cell.
//
//	limit := casegen.MinimumCellVolume(0.001) // 1e-13
func MinimumCellVolume(cellM float64) float64 {
	return float64(1e-4 * float64(float64(cellM*cellM)*cellM))
}

// meshQualityDict has each limit, so that a changed default of a new OpenFOAM
// version has no effect. The volume is the only limit with a unit: the others are
// angles and ratios, and -1 switches the limits for areas and lengths off.
func meshQualityDict(size Sizing) foamdict.Dict {
	return foamdict.Dict{}.
		With("maxNonOrtho", foamdict.Integer(65)).
		With("maxBoundarySkewness", foamdict.Integer(20)).
		With("maxInternalSkewness", foamdict.Integer(4)).
		With("maxConcave", foamdict.Integer(80)).
		With("minVol", foamdict.Scalar(MinimumCellVolume(size.SurfaceM))).
		With("minTetQuality", foamdict.Scalar(1e-15)).
		With("minArea", foamdict.Integer(-1)).
		With("minEdgeLength", foamdict.Integer(-1)).
		With("minTwist", foamdict.Scalar(0.02)).
		With("minDeterminant", foamdict.Scalar(0.001)).
		With("minFaceWeight", foamdict.Scalar(0.05)).
		With("minFaceFlatness", foamdict.Integer(-1)).
		With("minVolRatio", foamdict.Scalar(0.01)).
		With("minTriangleTwist", foamdict.Integer(-1)).
		With("minVolCollapseRatio", foamdict.Integer(-1)).
		With("nSmoothScale", foamdict.Integer(4)).
		With("errorReduction", foamdict.Scalar(0.75)).
		With("relaxed", foamdict.Dict{}.With("maxNonOrtho", foamdict.Integer(75)))
}
