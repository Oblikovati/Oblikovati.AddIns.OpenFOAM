// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

// Samples are the sections, the streamlines, and the surfaces of one request, by their names. The
// shapes have the raw fields of the files, as Sample tells. Files are the paths
// relative to the case folder. Outcome is that of the run that made the result: a
// sample is not better than its solve. Warnings name the lines that can be cut.
type Samples struct {
	Outcome  Outcome
	Files    map[string]string
	Shapes   map[string]vtp.PolyData
	Warnings []string
}

// SampleError is a request whose program or files have a fault, or that was stopped.
type SampleError struct{ Report StageReport }

// Error names the stage, its outcome, and its reason.
//
//	text := pipeline.SampleError{Report: report}.Error() // "sample: Failed: the program ..."
func (e SampleError) Error() string {
	return fmt.Sprintf("%s: %s: %s", e.Report.Stage, e.Report.Outcome, e.Report.Text())
}

// Sample makes sections, streamlines, and surfaces of patches from the last result of a study, without a
// new solve. It waits for a run of the study. The result has one entry for each name
// of the request, with lengths in m and the raw fields of the files: U is in m/s, and
// p is the kinematic pressure in m²/s² relative to the reference pressure of the case.
// casegen.StudyPressurePa changes a value of p into Pa.
//
// The last run can also be NotConverged or Stopped. Its fields are then no final
// result, and Sample does not tell it: use TakeSamples to get the outcome and the
// warnings about lines that can be cut.
//
// A NotReadyError is a refusal: a wrong request, or a study whose last run has no
// usable fields. A SampleError is a fault or a stop of the program.
//
//	shapes, err := engine.Sample(ctx, "S1", req)
//	pressure, err := shapes["mid"].AreaMean("p")
func (e Engine) Sample(ctx context.Context, studyID string, req casegen.SampleRequest) (map[string]vtp.PolyData, error) {
	samples, err := e.sample(ctx, studyID, req, func(Report) error { return nil })
	return samples.Shapes, err
}

// TakeSamples is Sample with the outcome of the run, the files, and the warnings. It
// refuses a study that is not equal to that of the last run, before a program starts:
// the density and the reference pressure of a changed study would give wrong pressures.
//
//	samples, err := engine.TakeSamples(ctx, s, req)
//	final := samples.Outcome == pipeline.Complete
func (e Engine) TakeSamples(ctx context.Context, s study.Study, req casegen.SampleRequest) (Samples, error) {
	return e.sample(ctx, s.ID, req, sameStudyDigest(s))
}

func sameStudyDigest(s study.Study) func(Report) error {
	digest := s.Digest() // "" for a study that cannot be encoded
	return func(solved Report) error {
		if digest == "" || digest != solved.StudyDigest {
			return errors.New("it has changed after its last run, expected the study of that run: run it again")
		}
		return nil
	}
}

// sample asks accept about the last run before it makes something.
func (e Engine) sample(ctx context.Context, studyID string, req casegen.SampleRequest, accept func(Report) error) (Samples, error) {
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
	sampling, err := e.openSampling(lock, studyID, req, accept)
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
	mesh    casegen.SampledMesh
	file    casegen.File
	time    string // the folder of the last result
	solved  Report
}

// openSampling makes no file and no folder.
func (e Engine) openSampling(lock *caseLock, studyID string, req casegen.SampleRequest, accept func(Report) error) (*sampling, error) {
	run, solved, time, mesh, err := e.openSolvedMesh(lock, studyID, accept)
	if err != nil {
		return nil, err
	}
	file, err := casegen.SamplingFile(req, mesh)
	return &sampling{run: run, request: req, mesh: mesh, file: file, time: time, solved: solved}, err
}

func (e Engine) openSolvedMesh(lock *caseLock, studyID string, accept func(Report) error) (*caseRun, Report, string, casegen.SampledMesh, error) {
	folder, err := e.Store.CaseFolder(studyID)
	if err != nil {
		return nil, Report{}, "", casegen.SampledMesh{}, err
	}
	solved, time, err := solvedResult(folder)
	if err == nil {
		err = accept(solved)
	}
	if err != nil {
		return nil, Report{}, "", casegen.SampledMesh{}, fmt.Errorf("study %s: %w", studyID, err)
	}
	run := &caseRun{engine: e, lock: lock, folder: folder, study: study.Study{ID: studyID}}
	mesh, err := run.sampledMesh(solved)
	return run, solved, time, mesh, err
}

// solvedResult finds the last run of a study and the folder with its last fields. The
// fields of a run that did not converge or was stopped are there to find the reason.
func solvedResult(folder string) (solved Report, time string, err error) {
	solved, err = readReport(folder)
	if err != nil {
		return Report{}, "", err
	}
	if !solved.Outcome.CanSample() {
		return Report{}, "", fmt.Errorf("the last run is %s, expected %s, %s, or %s", solved.Outcome, Complete, NotConverged, Stopped)
	}
	if fields := checkFields(folder); fields.Outcome != Complete {
		return Report{}, "", fmt.Errorf("the last run is %s and has no fields to sample, expected the velocity and the pressure of its last iteration: %s", solved.Outcome, fields.Text())
	}
	time, err = lastTime(folder)
	return solved, time, err
}

func (s *sampling) take(ctx context.Context) (Samples, error) {
	if err := s.prepare(); err != nil {
		return Samples{}, err
	}
	s.run.progress(StageSample, 0, 0)
	step := casegen.SampleStep(s.file, s.request.Fields)
	end := s.run.programWithLog(ctx, step, s.logPath(step))
	if verdict := judgeProgram(end, s.run.folder, casegen.Case{Files: []casegen.File{s.file}}); verdict.Outcome != Complete {
		return Samples{}, sampleFault(verdict)
	}
	return s.read()
}

// logPath is beside the results, because a sample changes no file of the run.
func (s *sampling) logPath(step casegen.Step) string {
	return s.path(casegen.SampleFolders(s.file, s.request)[0] + "/" + LogFile(step))
}

func (s *sampling) path(name string) string {
	return filepath.Join(s.run.folder, filepath.FromSlash(name))
}

// prepare removes the results of an equal request, so that a program that writes
// nothing cannot look like a success.
func (s *sampling) prepare() error {
	return preparePostProcess(s.run.folder, casegen.SampleFolders(s.file, s.request), s.file)
}

func preparePostProcess(caseFolder string, folders []string, file casegen.File) error {
	for _, folder := range folders {
		if err := os.RemoveAll(filepath.Join(caseFolder, filepath.FromSlash(folder))); err != nil {
			return fmt.Errorf("remove the old samples: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Join(caseFolder, filepath.FromSlash(folders[0])), 0o700); err != nil {
		return fmt.Errorf("folder for the samples: %w", err)
	}
	if err := os.WriteFile(filepath.Join(caseFolder, filepath.FromSlash(file.Path)), file.Content, 0o600); err != nil {
		return fmt.Errorf("sample request %q: %w", file.Path, err)
	}
	return nil
}

// read takes only the files of this request at the last time. The end of the program
// is no evidence for a result, so each name without one is in the error.
func (s *sampling) read() (Samples, error) {
	samples := Samples{Outcome: s.solved.Outcome, Files: map[string]string{}, Shapes: map[string]vtp.PolyData{}}
	if err := errors.Join(s.readSurfaces(samples), s.readStreamlines(&samples)); err != nil {
		return Samples{}, sampleFault(faulted("the program wrote no usable result for the request", err))
	}
	return samples, nil
}

func (s *sampling) readSurfaces(samples Samples) error {
	var faults []error
	for _, p := range s.request.Planes {
		samples.Files[p.Name] = casegen.SectionFile(s.file, s.time, p.Name)
		shape, err := s.section(p, samples.Files[p.Name])
		samples.Shapes[p.Name], faults = shape, append(faults, err)
	}
	for _, p := range s.request.Patches {
		samples.Files[p.Name] = casegen.SampledPatchPath(s.file, s.time, p.Name)
		shape, err := s.patches(p, samples.Files[p.Name])
		samples.Shapes[p.Name], faults = shape, append(faults, err)
	}
	return errors.Join(faults...)
}

func (s *sampling) readStreamlines(samples *Samples) error {
	var faults []error
	for _, l := range s.request.Streamlines {
		samples.Files[l.Name] = casegen.StreamlineFile(s.file, s.time, l.Name)
		shape, err := s.streamlines(l, samples.Files[l.Name])
		samples.Shapes[l.Name], faults = shape, append(faults, err)
		if err == nil {
			samples.Warnings = append(samples.Warnings, s.outsideFluid(l, shape)...)
			samples.Warnings = append(samples.Warnings, s.cutLines(l, shape)...)
		}
	}
	return errors.Join(faults...)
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

// patches refuses a surface without a triangle. The request had only patches with faces, so
// OpenFOAM did not make what it was asked for.
func (s *sampling) patches(p casegen.PatchSample, name string) (vtp.PolyData, error) {
	shape, err := s.shape(name)
	if err != nil {
		return vtp.PolyData{}, fmt.Errorf("patches %q: %w", p.Name, err)
	}
	if len(shape.Triangles) == 0 {
		return vtp.PolyData{}, fmt.Errorf("patches %q: the file %s has 0 triangles, expected one or more", p.Name, name)
	}
	return shape, nil
}

func (s *sampling) streamlines(l casegen.StreamlineSample, name string) (vtp.PolyData, error) {
	shape, err := s.shape(name)
	if errors.Is(err, os.ErrNotExist) && l.FromPatch == "" {
		return vtp.PolyData{}, fmt.Errorf("streamlines %q from %s have no tracks in the fluid, expected one or more start points in the fluid", l.Name, streamlineStart(l))
	}
	if err != nil {
		return vtp.PolyData{}, fmt.Errorf("streamlines %q from %s: %w", l.Name, streamlineStart(l), err)
	}
	if !(shape.LineLength() > 0) {
		return vtp.PolyData{}, fmt.Errorf("streamlines %q from %s have %d lines without a length, expected one or more with a length", l.Name, streamlineStart(l), len(shape.Lines))
	}
	return shape, nil
}

func streamlineStart(l casegen.StreamlineSample) string {
	switch {
	case l.Line != nil:
		return "a line"
	case l.At != nil:
		return "a point"
	default:
		return string(l.FromPatch)
	}
}

// outsideFluid warns when fewer point or line seeds than requested produced tracks.
// Bidirectional streamlines emit two tracks for every start point inside the fluid.
func (s *sampling) outsideFluid(l casegen.StreamlineSample, shape vtp.PolyData) []string {
	if l.FromPatch != "" || len(shape.Lines) >= 2*l.Count {
		return nil
	}
	missing := l.Count - len(shape.Lines)/2
	return []string{fmt.Sprintf("streamlines %q: %d of %d start points are not in the fluid", l.Name, missing, l.Count)}
}

// cutLines gives a warning when a line has as many points as the steps that it can
// have. Such a line ends in the fluid, and not at a wall or an opening.
func (s *sampling) cutLines(l casegen.StreamlineSample, shape vtp.PolyData) []string {
	limit, cut := casegen.StreamlineSteps(s.mesh), 0
	for _, line := range shape.Lines {
		if len(line) >= limit {
			cut++
		}
	}
	if cut == 0 {
		return nil
	}
	return []string{fmt.Sprintf("streamlines %q: %d of %d lines have the largest number of points, %d, and can be cut", l.Name, cut, len(shape.Lines), limit)}
}

// shape reads one result file, which must have finite values of the fields of the
// request.
func (s *sampling) shape(name string) (vtp.PolyData, error) {
	var shape vtp.PolyData
	err := readFile(s.path(name), func(file io.Reader) (err error) {
		shape, err = vtp.Read(file)
		return err
	})
	if err != nil {
		return vtp.PolyData{}, err
	}
	for _, name := range s.request.Fields {
		if err := checkFinite(shape, name); err != nil {
			return vtp.PolyData{}, err
		}
	}
	return shape, nil
}

func checkFinite(shape vtp.PolyData, name string) error {
	field, err := shape.Field(name)
	if err != nil {
		return err
	}
	for _, v := range field.Values {
		if !isFinite(v) {
			return fmt.Errorf("the field %q has the value %v, expected finite numbers", name, v)
		}
	}
	return nil
}
