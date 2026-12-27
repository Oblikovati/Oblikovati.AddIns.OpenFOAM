// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

const (
	// surfaceName is the name of the complete surface in the dictionary. Each
	// region has its own patch name, so it is not in a patch name.
	surfaceName = "domain"
	// cellsBetweenLevels is the number of cells from one refinement level to the next.
	cellsBetweenLevels = 3
	// lastLayerPart is the thickness of the layer farthest from the wall, as a
	// part of the surface cell.
	lastLayerPart = 0.5
)

func snappyHexMeshDict(in Input, size Sizing) foamdict.Dict {
	return foamdict.Dict{}.
		With("castellatedMesh", foamdict.Switch(true)).
		With("snap", foamdict.Switch(true)).
		With("addLayers", foamdict.Switch(in.Study.Mesh.Layers > 0)).
		With("geometry", foamdict.Dict{}.With(surfaceFile, surfaceGeometry(in.Surface))).
		With("castellatedMeshControls", castellatedControls(in)).
		With("snapControls", snapControls()).
		With("addLayersControls", layerControls(in)).
		With("meshQualityControls", meshQualityDict(finestCellM(in.Study.Mesh, size.SurfaceM))).
		With("setFormat", foamdict.Word("vtk")). // the leak path
		With("mergeTolerance", foamdict.Scalar(1e-6))
}

// surfaceGeometry gives each region its patch name. Without a name the patch
// would be domain_F0001.
func surfaceGeometry(surface domain.Surface) foamdict.Dict {
	return foamdict.Dict{}.
		With("type", foamdict.Word("triSurfaceMesh")).
		With("name", foamdict.Word(surfaceName)).
		With("regions", forEachRegion(surface, func(patch study.PatchID) foamdict.Dict {
			return foamdict.Dict{}.With("name", foamdict.Word(patch))
		}))
}

func forEachRegion(surface domain.Surface, entry func(study.PatchID) foamdict.Dict) foamdict.Dict {
	var regions foamdict.Dict
	for _, r := range surface.Regions {
		regions = regions.With(string(r.Patch), entry(r.Patch))
	}
	return regions
}

func castellatedControls(in Input) foamdict.Dict {
	level := foamdict.Integer(in.Study.Mesh.SurfaceLevel)
	features := foamdict.Dict{}.With("file", foamdict.Text(featureFile)).With("level", level)
	return foamdict.Dict{}.
		With("maxLocalCells", foamdict.Integer(100_000)).
		With("maxGlobalCells", foamdict.Integer(in.Study.Mesh.MaxCells)).
		With("minRefinementCells", foamdict.Integer(0)). // a small opening has few cells, and all of them count
		With("maxLoadUnbalance", foamdict.Scalar(0.1)).
		With("nCellsBetweenLevels", foamdict.Integer(cellsBetweenLevels)).
		With("resolveFeatureAngle", foamdict.Integer(30)).
		With("allowFreeStandingZoneFaces", foamdict.Switch(true)).
		With("features", foamdict.List{features}).
		With("refinementSurfaces", foamdict.Dict{}.With(surfaceName, surfaceRefinement(in))).
		With("refinementRegions", foamdict.Dict{}).
		With("locationInMesh", foamdict.Vector(in.Seeds.Inside)).
		With("locationsOutsideMesh", foamdict.List{foamdict.Vector(in.Seeds.Outside)})
}

// surfaceRefinement gives each region the patch type and refinement level that its use in the study needs.
func surfaceRefinement(in Input) foamdict.Dict {
	level := integers(in.Study.Mesh.SurfaceLevel, in.Study.Mesh.SurfaceLevel)
	isOpening := openingPatches(in.Study)
	return foamdict.Dict{}.
		With("level", level).
		With("regions", forEachRegion(in.Surface, func(patch study.PatchID) foamdict.Dict {
			patchType := foamdict.Word("wall")
			if isOpening[patch] {
				patchType = "patch"
			}
			lvl := patchLevel(in.Study.Mesh, patch)
			return foamdict.Dict{}.With("level", integers(lvl, lvl)).With("patchInfo", foamdict.Dict{}.With("type", patchType))
		}))
}

func openingPatches(s study.Study) map[study.PatchID]bool {
	patches := make(map[study.PatchID]bool, len(s.Openings))
	for _, o := range s.Openings {
		patches[o.Patch] = true
	}
	return patches
}

// snapControls uses only the edges of the feature file. A search for edges by
// angle can miss a designed edge.
//
// The mesher moves a point to an edge between two faces that are almost parallel only
// with multiRegionFeatureSnap. Without it, the border between two smooth CAD faces
// follows the cells, and the patches have a wrong area.
func snapControls() foamdict.Dict {
	return foamdict.Dict{}.
		With("nSmoothPatch", foamdict.Integer(3)).
		With("tolerance", foamdict.Scalar(2)).
		With("nSolveIter", foamdict.Integer(100)).
		With("nRelaxIter", foamdict.Integer(5)).
		With("nFeatureSnapIter", foamdict.Integer(10)).
		With("explicitFeatureSnap", foamdict.Switch(true)).
		With("implicitFeatureSnap", foamdict.Switch(false)).
		With("multiRegionFeatureSnap", foamdict.Switch(true))
}

func layerControls(in Input) foamdict.Dict {
	return foamdict.Dict{}.
		With("relativeSizes", foamdict.Switch(true)).
		With("expansionRatio", foamdict.Scalar(in.Study.Mesh.LayerGrowth)).
		With("finalLayerThickness", foamdict.Scalar(lastLayerPart)).
		With("minThickness", foamdict.Scalar(0.1)).
		With("layers", wallLayers(in)).
		With("nGrow", foamdict.Integer(0)).
		With("featureAngle", foamdict.Integer(100)).
		With("slipFeatureAngle", foamdict.Integer(30)).
		With("nLayerIter", foamdict.Integer(50)).
		With("nRelaxedIter", foamdict.Integer(20)).
		With("nRelaxIter", foamdict.Integer(5)).
		With("nSmoothSurfaceNormals", foamdict.Integer(1)).
		With("nSmoothNormals", foamdict.Integer(3)).
		With("nSmoothThickness", foamdict.Integer(10)).
		With("maxFaceThicknessRatio", foamdict.Scalar(0.5)).
		With("maxThicknessToMedialRatio", foamdict.Scalar(0.3)).
		With("minMedialAxisAngle", foamdict.Integer(90)).
		With("nMedialAxisIter", foamdict.Integer(10)).
		With("nBufferCellsNoExtrude", foamdict.Integer(0))
}

// wallLayers has no openings, because layers there would be across the flow.
func wallLayers(in Input) foamdict.Dict {
	isOpening := openingPatches(in.Study)
	count := foamdict.Dict{}.With("nSurfaceLayers", foamdict.Integer(in.Study.Mesh.Layers))
	var layers foamdict.Dict
	for _, r := range in.Surface.Regions {
		if !isOpening[r.Patch] {
			layers = layers.With(string(r.Patch), count)
		}
	}
	return layers
}
