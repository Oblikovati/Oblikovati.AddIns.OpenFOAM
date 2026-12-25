// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

// Samples are the sections and the streamlines of one request, by their names. The
// shapes have the raw fields of the files, as Sample tells. Files are the paths
// relative to the case folder. StudyDigest and Outcome are those of the run that made
// the result: a sample is not better than its solve.
type Samples struct {
	StudyDigest string
	Outcome     Outcome
	Files       map[string]string
	Shapes      map[string]vtp.PolyData
}

// SampleError is a request whose program or files have a fault, or that was stopped.
type SampleError struct{ Report StageReport }

func (e SampleError) Error() string {
	return fmt.Sprintf("%s: %s: %s", e.Report.Stage, e.Report.Outcome, e.Report.Reason)
}

// Sample makes sections and streamlines from the last result of a study, without a
// new solve. It waits for a run of the study. The result has one entry for each name
// of the request, with lengths in m and the raw fields of the files: U is in m/s, and
// p is the kinematic pressure in m²/s² relative to the reference pressure of the case.
// casegen.StudyPressurePa changes a value of p into Pa.
//
// A NotReadyError is a refusal: a wrong request, or a study whose last run has no
// usable fields. A SampleError is a fault or a stop of the program.
//
//	shapes, err := engine.Sample(ctx, "S1", req)
//	pressure, err := shapes["mid"].AreaMean("p")
func (e Engine) Sample(ctx context.Context, studyID string, req casegen.SampleRequest) (map[string]vtp.PolyData, error) {
	samples, err := e.TakeSamples(ctx, studyID, req)
	return samples.Shapes, err
}

// TakeSamples is Sample with the files of the shapes and the source of the result.
//
//	samples, err := engine.TakeSamples(ctx, "S1", req)
func (e Engine) TakeSamples(ctx context.Context, studyID string, req casegen.SampleRequest) (Samples, error) {
	if err := e.Window.Accept(e.Runtime.Version()); err != nil {
		return Samples{}, err
	}
	lock, err := e.Store.lock(ctx, studyID)
	if err == nil {
		defer lock.release()
	}
	if ctx.Err() != nil {
		return Samples{}, sampleFault(StageReport{Outcome: Stopped, Reason: "stopped before the start"})
	}
	if err != nil {
		return Samples{}, err
	}
	sampling, err := e.openSampling(lock, studyID, req)
	if err != nil {
		return Samples{}, NotReadyError{err}
	}
	return sampling.take(ctx)
}

func sampleFault(report StageReport) error {
	report.Stage = StageSample
	return SampleError{report}
}

// sampling is one request on one solved case.
type sampling struct {
	run     *caseRun // only its folder, its lock, and the ID of its study
	request casegen.SampleRequest
	file    casegen.File
	time    string // the folder of the last result
	solved  Report
}

// openSampling makes no file and no folder.
func (e Engine) openSampling(lock *caseLock, studyID string, req casegen.SampleRequest) (*sampling, error) {
	folder, err := e.Store.CaseFolder(studyID)
	if err != nil {
		return nil, err
	}
	solved, time, err := solvedResult(folder)
	if err != nil {
		return nil, fmt.Errorf("study %s: %w", studyID, err)
	}
	run := &caseRun{engine: e, lock: lock, folder: folder, study: study.Study{ID: studyID}}
	mesh, err := run.sampledMesh(solved)
	if err != nil {
		return nil, err
	}
	file, err := casegen.SamplingFile(req, mesh)
	return &sampling{run: run, request: req, file: file, time: time, solved: solved}, err
}

// solvedResult finds the last run of a study and the folder with its last fields. The
// fields of a run that did not converge or was stopped are there to find the reason.
func solvedResult(folder string) (solved Report, time string, err error) {
	solved, err = readReport(folder)
	if err != nil {
		return Report{}, "", err
	}
	if !slices.Contains([]Outcome{Complete, NotConverged, Stopped}, solved.Outcome) {
		return Report{}, "", fmt.Errorf("the last run is %s, expected %s, %s, or %s", solved.Outcome, Complete, NotConverged, Stopped)
	}
	if fields := checkFields(folder); fields.Outcome != Complete {
		return Report{}, "", fmt.Errorf("the last run is %s and has no fields to sample: %s", solved.Outcome, fields.Reason)
	}
	time, err = lastTime(folder)
	return solved, time, err
}

// sampledMesh takes the openings from the mesh itself. Their patches are those with
// the ID of a lid.
func (r *caseRun) sampledMesh(solved Report) (casegen.SampledMesh, error) {
	patches, err := r.meshPatches()
	mesh := casegen.SampledMesh{Cells: solved.Mesh.Cells, OpeningFaces: map[study.PatchID]int{}}
	for _, patch := range patches {
		if strings.HasPrefix(patch.Name, "L") && patch.Faces > 0 {
			mesh.OpeningFaces[study.PatchID(patch.Name)] = patch.Faces
		}
	}
	return mesh, err
}

func (s *sampling) take(ctx context.Context) (Samples, error) {
	if err := s.prepare(); err != nil {
		return Samples{}, err
	}
	s.run.progress(StageSample, 0, 0)
	end := s.run.programWithLog(ctx, casegen.PostProcess(s.file), s.logPath())
	if verdict := judgeProgram(end, s.run.folder, nil); verdict.Outcome != Complete {
		return Samples{}, sampleFault(verdict)
	}
	return s.read()
}

// logPath is beside the results, because a sample changes no file of the run.
func (s *sampling) logPath() string {
	return s.path(casegen.SampleFolders(s.file, s.request)[0] + "/log.postProcess")
}

func (s *sampling) path(name string) string {
	return filepath.Join(s.run.folder, filepath.FromSlash(name))
}

// prepare removes the results of an equal request, so that a program that writes
// nothing cannot look like a success.
func (s *sampling) prepare() error {
	folders := casegen.SampleFolders(s.file, s.request)
	for _, folder := range folders {
		if err := os.RemoveAll(s.path(folder)); err != nil {
			return fmt.Errorf("remove the old samples: %w", err)
		}
	}
	if err := os.MkdirAll(s.path(folders[0]), 0o700); err != nil {
		return fmt.Errorf("folder for the samples: %w", err)
	}
	if err := os.WriteFile(s.path(s.file.Path), s.file.Content, 0o600); err != nil {
		return fmt.Errorf("sample request %q: %w", s.file.Path, err)
	}
	return nil
}

// read takes only the files of this request at the last time. The end of the program
// is no evidence for a result, so each name without one is in the error.
func (s *sampling) read() (Samples, error) {
	samples := Samples{StudyDigest: s.solved.StudyDigest, Outcome: s.solved.Outcome, Files: map[string]string{}, Shapes: map[string]vtp.PolyData{}}
	var faults []error
	for _, p := range s.request.Planes {
		samples.Files[p.Name] = casegen.SectionFile(s.file, s.time, p.Name)
		shape, err := s.section(p, samples.Files[p.Name])
		samples.Shapes[p.Name], faults = shape, append(faults, err)
	}
	for _, l := range s.request.Streamlines {
		samples.Files[l.Name] = casegen.StreamlineFile(s.file, s.time, l.Name)
		shape, err := s.streamlines(l, samples.Files[l.Name])
		samples.Shapes[l.Name], faults = shape, append(faults, err)
	}
	if err := errors.Join(faults...); err != nil {
		return Samples{}, sampleFault(failure(err.Error()))
	}
	return samples, nil
}

// section refuses a plane without a surface. For a plane that does not touch the
// fluid, OpenFOAM writes a warning, no file, and the exit code 0 (v2512).
func (s *sampling) section(p casegen.PlaneSample, name string) (vtp.PolyData, error) {
	shape, err := s.shape(name)
	if errors.Is(err, os.ErrNotExist) || (err == nil && len(shape.Triangles) == 0) {
		return vtp.PolyData{}, fmt.Errorf("plane %q with the origin %v m and the normal %v has no surface, expected a plane that touches the fluid", p.Name, p.Origin, p.Normal)
	}
	if err != nil {
		return vtp.PolyData{}, fmt.Errorf("plane %q: %w", p.Name, err)
	}
	return shape, nil
}

func (s *sampling) streamlines(l casegen.StreamlineSample, name string) (vtp.PolyData, error) {
	shape, err := s.shape(name)
	if err != nil {
		return vtp.PolyData{}, fmt.Errorf("streamlines %q from %s: %w", l.Name, l.FromPatch, err)
	}
	if !(shape.LineLength() > 0) {
		return vtp.PolyData{}, fmt.Errorf("streamlines %q from %s have %d lines without a length, expected one or more with a length", l.Name, l.FromPatch, len(shape.Lines))
	}
	return shape, nil
}

// shape reads one result file, which must have the fields of the request.
func (s *sampling) shape(name string) (vtp.PolyData, error) {
	var shape vtp.PolyData
	err := readFile(s.path(name), func(file io.Reader) (err error) {
		shape, err = vtp.Read(file)
		return err
	})
	if err != nil {
		return vtp.PolyData{}, err
	}
	for _, field := range s.request.Fields {
		if _, err := shape.Field(field); err != nil {
			return vtp.PolyData{}, err
		}
	}
	return shape, nil
}
