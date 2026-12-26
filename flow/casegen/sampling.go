// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

// PlaneSample is a section through the fluid. Origin is a point of the plane in
// metres. Only the direction of Normal counts, and not its length. SizeM is the side
// of a cube around Origin in metres that limits the section, or 0 for no limit. A
// plane must cut the fluid. One that lies in an opening, or less than one cell from
// it, is refused unless its limit cube stays more than one cell away from that opening.
type PlaneSample struct {
	Name           string
	Origin, Normal domain.Point
	SizeM          float64
}

// StreamlineSample is a set of streamlines from Count points on an opening. Each
// point gives one line downstream and one line upstream. One of the two is very
// short, because the opening is at the edge of the fluid.
type StreamlineSample struct {
	Name      string
	FromPatch study.PatchID
	Count     int
}

// SampleRequest asks for sections, streamlines, and the surfaces of patches of a solved
// case. A name is the key of a result, so it is different for all of them. Fields
// has one or more of FieldPressure, FieldVelocity, and FieldShear.
type SampleRequest struct {
	Planes      []PlaneSample
	Streamlines []StreamlineSample
	Patches     []PatchSample
	Fields      []string
}

// SampledMesh is what a request needs of the mesh of a solved case. SurfaceCellM is
// that of the Case. Openings and Walls have only those with faces in the mesh: a face of
// the part that is outside the fluid is no wall.
type SampledMesh struct {
	Cells        int
	SurfaceCellM float64
	Openings     map[study.PatchID]SampledOpening
	Walls        []study.PatchID
}

// SampledOpening has the number of faces in the mesh and the corners of the surface
// in metres. A corner can be in the list again.
type SampledOpening struct {
	Faces   int
	Corners []domain.Point
}

func (m SampledMesh) openingIDs() []study.PatchID { return slices.Sorted(maps.Keys(m.Openings)) }

const (
	// maxSeeds limits the memory for one set of streamlines.
	maxSeeds = 1000
	// maxNameLength keeps the file names below the limit of each file system.
	maxNameLength = 64

	// A line crosses a cell in stepsPerCell steps. A line that is not parallel to
	// the cells enters up to 3 cells for each cell length.
	stepsPerCell     = 5
	cellsPerLength   = 3
	pathMargin       = 4 // for bends, and for sections smaller than each opening
	mostSteps        = 1_000_000
	sampleName       = "flowSample"
	planePrefix      = "plane_"
	requestDigestLen = 16
)

// SamplingFile is the dictionary for postProcess that makes the samples of a
// request. Its name has the digest of its content, so an equal request for an equal
// mesh gives the same file.
//
//	file, err := casegen.SamplingFile(req, mesh) // system/flowSample_<digest>
func SamplingFile(req SampleRequest, mesh SampledMesh) (File, error) {
	if err := checkSampleRequest(req, mesh); err != nil {
		return File{}, err
	}
	draft, err := renderSampling(sampleName, req, mesh)
	if err != nil {
		return File{}, err
	}
	sum := sha256.Sum256(draft.Content)
	return renderSampling(sampleName+"_"+hex.EncodeToString(sum[:])[:requestDigestLen], req, mesh)
}

// SectionFile is the result file of a plane in the folder of a time, relative to
// the case folder.
//
//	name := casegen.SectionFile(request, "110", "mid")
func SectionFile(request File, time, plane string) string {
	return path.Join("postProcessing", path.Base(request.Path), time, planePrefix+plane+".vtp")
}

// StreamlineFile is the result file of a set of streamlines in the folder of a
// time, relative to the case folder.
//
//	name := casegen.StreamlineFile(request, "110", "jet")
func StreamlineFile(request File, time, set string) string {
	return path.Join("postProcessing", "sets", streamlineFunction(path.Base(request.Path), set), time, "track0.vtp")
}

// SampleFolders are the folders with the results of a request for all times,
// relative to the case folder. The first one is always used, also without a surface.
//
//	folders := casegen.SampleFolders(request, req)
func SampleFolders(request File, req SampleRequest) []string {
	name := path.Base(request.Path)
	folders := []string{path.Join("postProcessing", name)}
	for _, s := range req.Streamlines {
		folders = append(folders, path.Join("postProcessing", "sets", streamlineFunction(name, s.Name)))
	}
	return folders
}

// PostProcess is the program that makes the samples of a request from the last
// result. It needs -fields: without it no field is loaded, and streamLine stops with
// "Cannot find scalar/vector field p" (measured with v2512). The list always has U,
// which the streamlines follow, also when a request asks only for p.
//
//	step := casegen.PostProcess(request)
func PostProcess(request File) Step {
	return Step{Program: "postProcess", Args: []string{"-dict", request.Path, "-fields", "(" + FieldPressure + " " + FieldVelocity + ")", "-latestTime"}}
}

// streamlineFunction is the name of a function object. OpenFOAM gives its name to
// the folder with the result.
func streamlineFunction(name, set string) string { return name + "_" + set }

func renderSampling(name string, req SampleRequest, mesh SampledMesh) (File, error) {
	functions := foamdict.Dict{}
	if needsShear(req.Fields) {
		functions = functions.With(FieldShear, wallShearStressObject())
	}
	if len(req.Planes)+len(req.Patches) > 0 {
		functions = functions.With(name, surfaces(req, mesh))
	}
	for _, s := range req.Streamlines {
		functions = functions.With(streamlineFunction(name, s.Name), streamlines(s, req.Fields, mesh))
	}
	files, err := renderFiles([]dictionaryFile{{"system", "dictionary", name, foamdict.Dict{}.With("functions", functions)}})
	if err != nil {
		return File{}, err
	}
	return files[0], nil
}

func sampledFields(names []string) foamdict.List {
	list := make(foamdict.List, len(names))
	for i, name := range names {
		list[i] = foamdict.Word(name)
	}
	return list
}

// surfaces has no format options, because binary data is the standard of vtp. A section
// keeps all its points: the standard filter "regularise" removes those with
// the values nearest to the cell centers, and the largest velocity in a pipe was then
// 5 % too low (0.003795 and not 0.003994 m/s, OpenFOAM v2512).
func surfaces(req SampleRequest, mesh SampledMesh) foamdict.Dict {
	shapes := foamdict.Dict{}
	for _, p := range req.Planes {
		shapes = shapes.With(planePrefix+p.Name, section(p))
	}
	for _, p := range req.Patches {
		shapes = shapes.With(patchPrefix+p.Name, patchSurface(p, mesh))
	}
	return functionObject("surfaces", "sampling").
		With("writeControl", foamdict.Word("writeTime")).
		With("fields", sampledFields(req.Fields)).
		With("interpolationScheme", foamdict.Word("cellPoint")).
		With("surfaceFormat", foamdict.Word("vtp")).
		With("surfaces", shapes)
}

func section(p PlaneSample) foamdict.Dict {
	d := entryType("cuttingPlane").
		With("planeType", foamdict.Word("pointAndNormal")).
		With("pointAndNormalDict", foamdict.Dict{}.
			With("point", foamdict.Vector(withoutNegativeZero(p.Origin))).
			With("normal", foamdict.Vector(direction(p.Normal)))).
		With("interpolate", foamdict.Switch(true)).
		With("regularise", foamdict.Switch(false))
	if p.SizeM > 0 {
		low, high := planeBox(p)
		d = d.With("bounds", foamdict.Sequence{foamdict.Vector(low), foamdict.Vector(high)})
	}
	return d
}

// direction gives a normal whose largest component is 1. OpenFOAM refuses a very
// short normal, and each length is permitted here.
func direction(normal domain.Point) domain.Point {
	size := max(math.Abs(normal[0]), math.Abs(normal[1]), math.Abs(normal[2]))
	for axis := range normal {
		normal[axis] /= size
	}
	return withoutNegativeZero(normal)
}

// withoutNegativeZero makes equal requests equal in the file too: 0 and -0 are equal
// numbers with different texts.
func withoutNegativeZero(p domain.Point) domain.Point {
	for axis := range p {
		p[axis] += 0
	}
	return p
}

// streamlines follows the flow in both directions, because the seeds of an outlet
// leave the fluid at once when they go downstream. A part of an opening can also have
// a flow in the opposite direction. The axis of the seeds is mandatory: without it
// there is a fatal block in the log, no line, and the exit code 0 (v2512).
func streamlines(s StreamlineSample, fields []string, mesh SampledMesh) foamdict.Dict {
	return functionObject("streamLine", "fieldFunctionObjects").
		With("writeControl", foamdict.Word("writeTime")).
		With("setFormat", foamdict.Word("vtk")).
		With("direction", foamdict.Word("bidirectional")).
		With("U", foamdict.Word(FieldVelocity)).
		With("fields", sampledFields(fields)).
		With("lifeTime", foamdict.Integer(StreamlineSteps(mesh))).
		With("nSubCycle", foamdict.Integer(stepsPerCell)).
		With("seedSampleSet", entryType("patchSeed").
			With("patches", foamdict.List{foamdict.Word(s.FromPatch)}).
			With("axis", foamdict.Word("x")).
			With("maxPoints", foamdict.Integer(s.Count)))
}

// StreamlineSteps is the largest number of steps of one line. It ends a line that goes
// round in a vortex and never leaves the fluid. The unit is cells and not metres, so
// it does not change with the size of a part. The cells of the fluid divided by the
// faces of the smallest opening are the length in cells of a pipe with this section.
//
// This is an estimate and no bound: a passage that is much narrower than each opening
// can be longer in cells. A line has one point for each step, so a line with this
// number of points can be cut (v2512). The number of all cells would be no bound for a
// vortex either, and could need too much memory.
//
//	cut := len(line) >= casegen.StreamlineSteps(mesh)
func StreamlineSteps(mesh SampledMesh) int {
	smallest := math.MaxInt
	for _, opening := range mesh.Openings {
		smallest = min(smallest, opening.Faces)
	}
	pathCells := math.Ceil(float64(mesh.Cells) / float64(smallest))
	return int(min(mostSteps, stepsPerCell*cellsPerLength*pathMargin*pathCells))
}

func checkSampleRequest(req SampleRequest, mesh SampledMesh) error {
	if len(req.Planes)+len(req.Streamlines)+len(req.Patches) == 0 {
		return errors.New("the request has 0 planes, 0 sets of streamlines, and 0 surfaces of patches, expected one or more")
	}
	return cmp.Or(
		errors.Join(checkSampleNames(req), checkSampleFields(req.Fields), checkShearRequest(req)),
		firstFault(req.Planes, mesh, checkPlane),
		firstFault(req.Streamlines, mesh, checkStreamlines),
		firstFault(req.Patches, mesh, checkPatchSample),
	)
}

func firstFault[S PlaneSample | StreamlineSample | PatchSample](samples []S, mesh SampledMesh, check func(S, SampledMesh) error) error {
	for _, s := range samples {
		if err := check(s, mesh); err != nil {
			return err
		}
	}
	return nil
}

func (r SampleRequest) names() []string {
	var names []string
	for _, p := range r.Planes {
		names = append(names, p.Name)
	}
	for _, s := range r.Streamlines {
		names = append(names, s.Name)
	}
	for _, p := range r.Patches {
		names = append(names, p.Name)
	}
	return names
}

// checkSampleNames compares without case, because a name is a file name and some
// file systems have one file for "Mid" and "mid".
func checkSampleNames(req SampleRequest) error {
	used := map[string]bool{}
	for _, name := range req.names() {
		if name == "" || len(name) > maxNameLength || strings.ContainsFunc(name, refusedInName) {
			return fmt.Errorf("sample name %q: expected 1 to %d ASCII letters, digits, and the character _", name, maxNameLength)
		}
		if used[strings.ToLower(name)] {
			return fmt.Errorf("sample name %q is used two times, expected a different name for each plane, set of streamlines, and surface", name)
		}
		used[strings.ToLower(name)] = true
	}
	return nil
}

func refusedInName(r rune) bool {
	letter := 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
	return !letter && !strings.ContainsRune("0123456789_", r)
}

func checkSampleFields(fields []string) error {
	if len(fields) == 0 {
		return fmt.Errorf("the request has 0 fields, expected one or more of %s, %s, %s", FieldPressure, FieldVelocity, FieldShear)
	}
	for i, field := range fields {
		if field != FieldPressure && field != FieldVelocity && field != FieldShear {
			return fmt.Errorf("field %q: expected %s, %s, or %s", field, FieldPressure, FieldVelocity, FieldShear)
		}
		if slices.Contains(fields[:i], field) {
			return fmt.Errorf("field %q is in the request two times, expected one time", field)
		}
	}
	return nil
}

func checkPlane(p PlaneSample, mesh SampledMesh) error {
	for _, v := range slices.Concat(p.Origin[:], p.Normal[:]) {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("plane %q has the origin %v m and the normal %v, expected finite numbers", p.Name, p.Origin, p.Normal)
		}
	}
	if p.Normal == (domain.Point{}) {
		return fmt.Errorf("plane %q has the normal %v, expected a direction with a length above 0", p.Name, p.Normal)
	}
	return checkPlaneNearOpenings(p, mesh)
}

func checkStreamlines(s StreamlineSample, mesh SampledMesh) error {
	if s.Count < 1 || s.Count > maxSeeds {
		return fmt.Errorf("streamlines %q: got %d points, expected 1 to %d", s.Name, s.Count, maxSeeds)
	}
	if mesh.Openings[s.FromPatch].Faces < 1 {
		return fmt.Errorf("streamlines %q start on the patch %q, expected an opening of the case: %s", s.Name, s.FromPatch, patchNames(mesh.openingIDs()))
	}
	if mesh.Cells < 1 {
		return fmt.Errorf("streamlines %q: the mesh has %d cells, expected 1 or more", s.Name, mesh.Cells)
	}
	return nil
}
