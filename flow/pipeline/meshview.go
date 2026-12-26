// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

// BadFaces is one bad face, cell, or point set written by checkMesh -writeSets vtp.
// Set is the name chosen by checkMesh, for example "nonOrthoFaces".
type BadFaces struct {
	Set   string
	Shape vtp.PolyData
}

// FindBadFaces reads the VTP files that checkMesh -writeSets vtp wrote under
// postProcessing/constant/<set>/<set>.vtp. It starts no OpenFOAM program, supports both
// face sets (Polys) and point/cell sets (Verts), and ignores files such as leakPath.vtp.
//
//	sets, err := pipeline.FindBadFaces(storeRoot, s.ID)
func FindBadFaces(storeRoot, studyID string) ([]BadFaces, error) {
	folder, err := Store{root: storeRoot}.CaseFolder(studyID)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(folder, "postProcessing", "constant")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read bad mesh sets in %q: %w", dir, err)
	}
	return readBadSets(dir, entries)
}

func readBadSets(dir string, entries []fs.DirEntry) ([]BadFaces, error) {
	var sets []BadFaces
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		shape, found, err := readBadSet(dir, entry.Name())
		if err != nil {
			return nil, err
		}
		if found {
			sets = append(sets, BadFaces{Set: entry.Name(), Shape: shape})
		}
	}
	return sets, nil
}

func readBadSet(dir, set string) (shape vtp.PolyData, found bool, err error) {
	path := filepath.Join(dir, set, set+".vtp")
	err = readFile(path, func(file io.Reader) error {
		shape, err = vtp.Read(file)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return vtp.PolyData{}, false, nil
	}
	if err != nil {
		return vtp.PolyData{}, false, fmt.Errorf("bad set %q (%s): %w", set, path, err)
	}
	return shape, true, nil
}

// FindLeakPath reads the leak path VTP that snappyHexMesh wrote at
// postProcessing/constant/leakPath.vtp. It returns an error naming the file
// when the file is missing, damaged, or has fewer than 2 points.
//
//	path, err := pipeline.FindLeakPath(storeRoot, s.ID)
func FindLeakPath(storeRoot, studyID string) (vtp.PolyData, error) {
	folder, err := Store{root: storeRoot}.CaseFolder(studyID)
	if err != nil {
		return vtp.PolyData{}, err
	}
	full := filepath.Join(folder, filepath.FromSlash(leakPathFile))
	var shape vtp.PolyData
	err = readFile(full, func(r io.Reader) (err error) {
		shape, err = vtp.Read(r)
		return err
	})
	if err != nil {
		return vtp.PolyData{}, fmt.Errorf("leak path %q: %w", full, err)
	}
	if len(shape.Points) < 2 {
		return vtp.PolyData{}, fmt.Errorf("leak path %q has %d points, expected at least 2 points", full, len(shape.Points))
	}
	return shape, nil
}

// MeshView samples the mesh polygons at time 0 without needing a solver solution, so it
// also works after a checkMesh failure. When section is nil it samples all mesh boundary
// patches under key casegen.MeshWalls; otherwise it samples the cut cells of section.
//
//	shapes, err := engine.MeshView(ctx, s.ID, nil)
func (e Engine) MeshView(ctx context.Context, studyID string, section *casegen.PlaneSample) (map[string]vtp.PolyData, error) {
	if err := e.Window.Accept(e.Runtime.Version()); err != nil {
		return nil, err
	}
	lock, err := e.Store.lock(ctx, studyID)
	if err == nil {
		defer lock.release()
	}
	if ctx.Err() != nil {
		return nil, sampleFault(StageReport{Outcome: Stopped, Reason: "stopped before the start"})
	}
	if err != nil {
		return nil, err
	}
	return e.runMeshView(ctx, lock, studyID, section)
}

func (e Engine) runMeshView(ctx context.Context, lock *caseLock, studyID string, section *casegen.PlaneSample) (map[string]vtp.PolyData, error) {
	folder, file, name, err := e.openMeshView(studyID, section)
	if err != nil {
		return nil, NotReadyError{err}
	}
	outFolder := casegen.MeshViewFolder(file)
	if err := preparePostProcess(folder, []string{outFolder}, file); err != nil {
		return nil, err
	}
	run := &caseRun{engine: e, lock: lock, folder: folder, study: study.Study{ID: studyID}}
	run.progress(StageSample, 0, 0)
	step := casegen.MeshViewStep(file)
	logPath := filepath.Join(folder, filepath.FromSlash(outFolder), LogFile(step))
	end := run.programWithLog(ctx, step, logPath)
	if verdict := judgeProgram(end, folder, casegen.Case{Files: []casegen.File{file}}); verdict.Outcome != Complete {
		return nil, sampleFault(verdict)
	}
	return readMeshViewShape(folder, file, name)
}

func (e Engine) openMeshView(studyID string, section *casegen.PlaneSample) (string, casegen.File, string, error) {
	folder, err := e.Store.CaseFolder(studyID)
	if err != nil {
		return "", casegen.File{}, "", err
	}
	if err := checkMeshPresent(folder, studyID); err != nil {
		return "", casegen.File{}, "", err
	}
	file, name, err := casegen.MeshViewFile(section)
	if err != nil {
		return "", casegen.File{}, "", err
	}
	return folder, file, name, nil
}

func checkMeshPresent(folder, studyID string) error {
	for _, rel := range []string{"constant/polyMesh/boundary", "0/p"} {
		if _, err := os.Stat(filepath.Join(folder, filepath.FromSlash(rel))); err != nil {
			return fmt.Errorf("study %s has no mesh on this computer (missing %s), expected a case with a mesh", studyID, rel)
		}
	}
	return nil
}

func readMeshViewShape(folder string, file casegen.File, name string) (map[string]vtp.PolyData, error) {
	rel := casegen.MeshSurfaceFile(file, name)
	var shape vtp.PolyData
	err := readFile(filepath.Join(folder, filepath.FromSlash(rel)), func(r io.Reader) (err error) {
		shape, err = vtp.Read(r)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(shape.Edges) == 0) {
		fault := fmt.Errorf("mesh surface %q (%s) has no edges, expected a surface that touches the mesh", name, rel)
		return nil, sampleFault(faulted("the program wrote no mesh surface for the request", fault))
	}
	if err != nil {
		return nil, sampleFault(faulted("the mesh surface cannot be read", err))
	}
	return map[string]vtp.PolyData{name: shape}, nil
}
