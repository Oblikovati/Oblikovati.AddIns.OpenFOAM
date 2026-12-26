// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"

	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

const forceName = "flowForce"

// ForceSample asks for the fluid force and moment about the origin on one group of walls.
// Without a wall it uses all walls in the mesh. A wall without faces in the mesh is refused.
type ForceSample struct {
	Name  string
	Walls []study.PatchID
}

// ForceFile is the dictionary for simpleFoam -postProcess that calculates fluid forces and
// moments about the origin on each wall group. Its name has the digest of its content, so
// equal requests for equal meshes give the same file.
//
//	file, err := casegen.ForceFile([]casegen.ForceSample{{Name: "bore", Walls: []study.PatchID{"F0001"}}}, 998.2, mesh)
func ForceFile(samples []ForceSample, densityKgM3 float64, mesh SampledMesh) (File, error) {
	if err := checkForceRequest(samples, densityKgM3, mesh); err != nil {
		return File{}, err
	}
	draft, err := renderForces(forceName, samples, densityKgM3, mesh)
	if err != nil {
		return File{}, err
	}
	sum := sha256.Sum256(draft.Content)
	return renderForces(forceName+"_"+hex.EncodeToString(sum[:])[:requestDigestLen], samples, densityKgM3, mesh)
}

// ForceStep returns the program that evaluates a force request on one rank.
//
//	step := casegen.ForceStep(request)
func ForceStep(request File) Step { return solverPostProcess(request) }

// ForceFunction is the OpenFOAM function-object name for one group in a force request.
//
//	fn := casegen.ForceFunction(request, "bore")
func ForceFunction(request File, name string) string { return path.Base(request.Path) + "_" + name }

// ForceDataFile is the force.dat output path for one group at a time, relative to the case folder.
//
//	rel := casegen.ForceDataFile(request, "110", "bore")
func ForceDataFile(request File, time, name string) string {
	return path.Join("postProcessing", ForceFunction(request, name), time, "force.dat")
}

// MomentDataFile is the moment.dat output path for one group at a time, relative to the case folder.
//
//	rel := casegen.MomentDataFile(request, "110", "bore")
func MomentDataFile(request File, time, name string) string {
	return path.Join("postProcessing", ForceFunction(request, name), time, "moment.dat")
}

// ForceFolders are the postProcessing folders belonging to a force request. The first folder
// holds the program log; the remaining folders hold OpenFOAM's output for each group.
//
//	folders := casegen.ForceFolders(request, samples)
func ForceFolders(request File, samples []ForceSample) []string {
	folders := make([]string, 0, len(samples)+1)
	folders = append(folders, path.Join("postProcessing", path.Base(request.Path)))
	for _, s := range samples {
		folders = append(folders, path.Join("postProcessing", ForceFunction(request, s.Name)))
	}
	return folders
}

func renderForces(name string, samples []ForceSample, densityKgM3 float64, mesh SampledMesh) (File, error) {
	functions := foamdict.Dict{}
	for _, s := range samples {
		functions = functions.With(name+"_"+s.Name, forceObject(s, densityKgM3, mesh))
	}
	files, err := renderFiles([]dictionaryFile{{"system", "dictionary", name, foamdict.Dict{}.With("functions", functions)}})
	if err != nil {
		return File{}, err
	}
	return files[0], nil
}

func forceObject(s ForceSample, densityKgM3 float64, mesh SampledMesh) foamdict.Dict {
	var names foamdict.List
	for _, patch := range s.wallsFrom(mesh) {
		names = append(names, foamdict.Word(patch))
	}
	return functionObject("forces", "forces").
		With("writeControl", foamdict.Word("writeTime")).
		With("patches", names).
		With("rho", foamdict.Word("rhoInf")).
		With("rhoInf", foamdict.Scalar(densityKgM3)).
		With("CofR", foamdict.Vector{})
}

func (s ForceSample) wallsFrom(mesh SampledMesh) []study.PatchID {
	walls := s.Walls
	if len(walls) == 0 {
		walls = mesh.Walls
	}
	return slices.Compact(slices.Sorted(slices.Values(walls)))
}

func checkForceRequest(samples []ForceSample, densityKgM3 float64, mesh SampledMesh) error {
	if len(samples) == 0 {
		return errors.New("the request has 0 force groups, expected one or more")
	}
	if !(densityKgM3 > 0) || math.IsInf(densityKgM3, 0) {
		return fmt.Errorf("density %g kg/m3: expected a finite number above 0", densityKgM3)
	}
	names := make([]string, len(samples))
	for i, s := range samples {
		names[i] = s.Name
	}
	if err := checkUniqueNames(names, "force group"); err != nil {
		return err
	}
	present := slices.Sorted(slices.Values(mesh.Walls))
	for _, s := range samples {
		if err := checkForceWalls(s, present); err != nil {
			return err
		}
	}
	return nil
}

func checkForceWalls(s ForceSample, present []study.PatchID) error {
	if len(present) == 0 {
		return fmt.Errorf("force group %q: the mesh has 0 walls, expected one or more walls in the fluid", s.Name)
	}
	for _, patch := range s.Walls {
		if !slices.Contains(present, patch) {
			return fmt.Errorf("force group %q: patch %q is not a wall in the mesh, expected one of %s", s.Name, patch, patchNames(present))
		}
	}
	return nil
}
