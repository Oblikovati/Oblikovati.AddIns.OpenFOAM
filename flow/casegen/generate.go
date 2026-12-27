// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// NewInput prepares the input of Generate from a study and the facets of its body.
// The points and the case files then use the same cell size.
//
//	in, err := casegen.NewInput(s, snap, 4)
func NewInput(s study.Study, snap domain.Snapshot, ranks int) (Input, error) {
	openings, err := readyOpenings(s, snap)
	if err != nil {
		return Input{}, err
	}
	surface, err := domain.Assemble(s, snap)
	if err != nil {
		return Input{}, err
	}
	size, err := Size(s, surface, openings.smallestM())
	if err != nil {
		return Input{}, err
	}
	seeds, err := domain.FindSeeds(s, snap, size.SurfaceM)
	if err != nil {
		return Input{}, err
	}
	return Input{Study: s, Snapshot: snap, Surface: surface, Seeds: seeds, Ranks: ranks}, nil
}

// Generate gives all files of the case, sorted by path, and the relation of the
// case to the study. It refuses a study with findings. Equal input gives equal
// bytes.
//
//	made, err := casegen.Generate(in)
func Generate(in Input) (Case, error) {
	if in.Ranks < 1 {
		return Case{}, fmt.Errorf("the case is for %d ranks, expected 1 or more", in.Ranks)
	}
	openings, err := readyOpenings(in.Study, in.Snapshot)
	if err != nil {
		return Case{}, err
	}
	size, err := Size(in.Study, in.Surface, openings.smallestM())
	if err != nil {
		return Case{}, err
	}
	files, err := caseFiles(in, size)
	if err != nil {
		return Case{}, err
	}
	slices.SortFunc(files, func(a, b File) int { return cmp.Compare(a.Path, b.Path) })
	reference, err := ReferencePressurePa(in.Study)
	return Case{Ranks: in.Ranks, Files: files, Sources: sourceMap(in), Openings: openings,
		ReferencePressurePa: reference, SurfaceCellM: size.SurfaceM,
		Notices: domain.CheckFronts(domain.RoomsInFront(in.Study, in.Snapshot), size.SurfaceM)}, err
}

func caseFiles(in Input, size Sizing) ([]File, error) {
	if in.Study.InsidePointM != nil {
		if err := domain.CheckInsidePoint(in.Study, in.Snapshot, in.Surface, size.SurfaceM, in.Seeds.Inside); err != nil {
			return nil, err
		}
	}
	mesh, err := MeshFiles(in, size)
	if err != nil {
		return nil, err
	}
	fields, err := fieldFiles(in)
	if err != nil {
		return nil, err
	}
	solver, err := solverFiles(in)
	if err != nil {
		return nil, err
	}
	return slices.Concat(mesh, fields, solver), nil
}

// smallestM is infinite without openings, and Size refuses that.
func (o OpeningSizes) smallestM() float64 {
	smallest := math.Inf(1)
	for _, diameter := range o.DiameterM {
		smallest = min(smallest, diameter)
	}
	return smallest
}

// readyOpenings measures the openings and refuses a study with findings. The
// findings go before an error of the measurement, because an incomplete study or a
// changed hole is frequently the reason for it.
func readyOpenings(s study.Study, snap domain.Snapshot) (OpeningSizes, error) {
	findings := study.Check(s)
	if len(findings) == 0 {
		findings = checkWallMotion(s, snap)
	}
	findings = append(findings, domain.CheckWitnesses(s, snap)...)
	openings, err := measureOpenings(s, snap)
	if err == nil {
		findings = append(findings, study.CheckRegime(s, openings.DiameterM, openings.AreaM2)...)
	}
	if len(findings) == 0 {
		return openings, err
	}
	messages := make([]string, len(findings))
	for i, f := range findings {
		messages[i] = fmt.Sprintf("%s (%s): %s", f.Code, f.Target, f.Message)
	}
	return OpeningSizes{}, fmt.Errorf("the study has %d findings, expected none: %s", len(findings), strings.Join(messages, "; "))
}

func measureOpenings(s study.Study, snap domain.Snapshot) (OpeningSizes, error) {
	sizes := OpeningSizes{map[study.PatchID]float64{}, map[study.PatchID]float64{}}
	for _, o := range s.Openings {
		lid, err := domain.LidForOpening(snap, o, s.Domain)
		if err != nil {
			return OpeningSizes{}, fmt.Errorf("opening %s: %w", o.Patch, err)
		}
		sizes.DiameterM[o.Patch], sizes.AreaM2[o.Patch] = domain.HydraulicDiameter(lid), domain.Area(lid)
	}
	return sizes, nil
}

// studySources are the places that come from one field of the study.
var studySources = SourceMap{
	"constant/transportProperties":                                    fieldSource("fluid"),
	"constant/triSurface/" + surfaceFile:                              fieldSource("domain"),
	"constant/triSurface/" + featureFile:                              fieldSource("domain"),
	"system/blockMeshDict":                                            fieldSource("mesh"),
	"system/snappyHexMeshDict":                                        fieldSource("mesh"),
	"system/snappyHexMeshDict/geometry":                               fieldSource("domain"),
	"system/snappyHexMeshDict/castellatedMeshControls/maxGlobalCells": fieldSource("mesh.maxCells"),
	"system/snappyHexMeshDict/castellatedMeshControls/locationInMesh": fieldSource("openings"),
	"system/snappyHexMeshDict/addLayersControls":                      fieldSource("mesh.layers"),
	"system/snappyHexMeshDict/addLayersControls/expansionRatio":       fieldSource("mesh.layerGrowth"),
	"system/meshQualityDict":                                          fieldSource("mesh"),
	"system/controlDict/endTime":                                      fieldSource("stop.maxIterations"),
	"system/fvSolution/SIMPLE/residualControl":                        fieldSource("stop.residualTarget"),
}

func fieldSource(name string) study.Source { return study.Source{Kind: study.SourceField, ID: name} }

// sourceMap leads from a place in the case to the part of the study that repairs it.
func sourceMap(in Input) SourceMap {
	sources := maps.Clone(studySources)
	if in.Study.InsidePointM != nil {
		sources["system/snappyHexMeshDict/castellatedMeshControls/locationInMesh"] = fieldSource("domain.insidePoint")
	}
	if in.Study.Stop.VelocityRelaxation > 0 {
		sources["system/fvSolution/relaxationFactors/equations/U"] = fieldSource("stop.velocityRelaxation")
	}
	for _, r := range in.Surface.Regions {
		addPatchSources(sources, in.Study, r.Patch)
	}
	return sources
}

// addPatchSources gives the condition for the solver and the patch for the mesher,
// because a condition does not change the mesh.
func addPatchSources(sources SourceMap, s study.Study, patch study.PatchID) {
	id := string(patch)
	mesher := study.Source{Kind: study.SourcePatch, ID: id}
	source := mesher
	if c, found := s.ConditionOn(patch); found {
		source = study.Source{Kind: study.SourceCondition, ID: c.ID}
	}
	for _, field := range []string{FieldVelocity, FieldPressure} {
		sources["0/"+field+"/boundaryField/"+id] = source
	}
	const snappy = "system/snappyHexMeshDict/"
	sources[snappy+"geometry/"+surfaceFile+"/regions/"+id] = mesher
	sources[snappy+"castellatedMeshControls/refinementSurfaces/"+surfaceName+"/regions/"+id] = mesher
	if !openingPatches(s)[patch] {
		sources[snappy+"addLayersControls/layers/"+id] = mesher
		return
	}
	for _, monitor := range []string{pressureMonitor, flowMonitor, grossMonitor} {
		sources["system/controlDict/functions/"+monitor+id] = source
	}
}
