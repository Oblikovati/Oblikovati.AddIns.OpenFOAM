// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/study"
)

// ForceParts holds the fluid force in N and moment in N*m about the origin.
type ForceParts struct {
	ForceN   domain.Point
	MomentNM domain.Point
}

// Force holds the total, pressure, and viscous force and moment about the origin on one
// group of walls, together with the outcome of the run that produced them.
type Force struct {
	Name     string
	Total    ForceParts
	Pressure ForceParts
	Viscous  ForceParts
	Outcome  Outcome
}

// Along projects the force along axis and computes the moment about axis. A zero or
// non-finite axis direction returns 0, 0.
//
//	fx, mz := force.Total.Along(domain.Axis{Origin: domain.Point{0, 1, 0}, Direction: domain.Point{0, 0, 1}})
func (f ForceParts) Along(axis domain.Axis) (forceN, momentNM float64) {
	d := axis.Direction
	length := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if !(length > 0) || math.IsInf(length, 0) {
		return 0, 0
	}
	a := domain.Point{d[0] / length, d[1] / length, d[2] / length}
	p, fv, mv := axis.Origin, f.ForceN, f.MomentNM
	pxf := domain.Point{
		p[1]*fv[2] - p[2]*fv[1],
		p[2]*fv[0] - p[0]*fv[2],
		p[0]*fv[1] - p[1]*fv[0],
	}
	shifted := domain.Point{mv[0] - pxf[0], mv[1] - pxf[1], mv[2] - pxf[2]}
	return dotPoint(fv, a), dotPoint(shifted, a)
}

func dotPoint(a, b domain.Point) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

// Forces computes fluid forces and moments about the origin on each wall group from the
// last result of a study, without a new solve. It refuses a study whose digest changed
// after its last run, or a group that names a face outside the fluid.
//
//	forces, err := engine.Forces(ctx, s, []casegen.ForceSample{{Name: "bore", Walls: []study.PatchID{"F0001"}}})
func (e Engine) Forces(ctx context.Context, s study.Study, samples []casegen.ForceSample) ([]Force, error) {
	if err := e.Window.Accept(e.Runtime.Version()); err != nil {
		return nil, err
	}
	lock, err := e.Store.lock(ctx, s.ID)
	if err == nil {
		defer lock.release()
	}
	if ctx.Err() != nil {
		return nil, sampleFault(StageReport{Outcome: Stopped, Reason: "stopped before the start"})
	}
	if err != nil {
		return nil, err
	}
	job, err := e.openForces(lock, s, samples)
	if err != nil {
		return nil, NotReadyError{err}
	}
	return job.take(ctx)
}

type forceJob struct {
	run     *caseRun
	samples []casegen.ForceSample
	file    casegen.File
	time    string
	solved  Report
}

func (e Engine) openForces(lock *caseLock, s study.Study, samples []casegen.ForceSample) (*forceJob, error) {
	run, solved, time, mesh, err := e.openSolvedMesh(lock, s.ID, sameStudyDigest(s))
	if err != nil {
		return nil, err
	}
	file, err := casegen.ForceFile(samples, s.Fluid.DensityKgM3, mesh)
	if err != nil {
		return nil, err
	}
	return &forceJob{run: run, samples: samples, file: file, time: time, solved: solved}, nil
}

func (j *forceJob) take(ctx context.Context) ([]Force, error) {
	folders := casegen.ForceFolders(j.file, j.samples)
	if err := preparePostProcess(j.run.folder, folders, j.file); err != nil {
		return nil, err
	}
	j.run.progress(StageSample, 0, 0)
	step := casegen.ForceStep(j.file)
	logPath := filepath.Join(j.run.folder, filepath.FromSlash(folders[0]+"/"+LogFile(step)))
	end := j.run.programWithLog(ctx, step, logPath)
	if verdict := judgeProgram(end, j.run.folder, casegen.Case{Files: []casegen.File{j.file}}); verdict.Outcome != Complete {
		return nil, sampleFault(verdict)
	}
	return j.read()
}

func (j *forceJob) read() ([]Force, error) {
	out := make([]Force, 0, len(j.samples))
	var faults []error
	for _, s := range j.samples {
		f, err := j.readOne(s.Name)
		if err != nil {
			faults = append(faults, err)
			continue
		}
		out = append(out, f)
	}
	if err := errors.Join(faults...); err != nil {
		return nil, sampleFault(faulted("the program wrote no usable force result for the request", err))
	}
	return out, nil
}

func (j *forceJob) readOne(name string) (Force, error) {
	forcePath := filepath.Join(j.run.folder, filepath.FromSlash(casegen.ForceDataFile(j.file, j.time, name)))
	momentPath := filepath.Join(j.run.folder, filepath.FromSlash(casegen.MomentDataFile(j.file, j.time, name)))
	fTotal, fPress, fVisc, fErr := readForceTriple(forcePath)
	mTotal, mPress, mVisc, mErr := readForceTriple(momentPath)
	if err := errors.Join(fErr, mErr); err != nil {
		return Force{}, fmt.Errorf("force group %q: %w", name, err)
	}
	return Force{
		Name:     name,
		Total:    ForceParts{ForceN: fTotal, MomentNM: mTotal},
		Pressure: ForceParts{ForceN: fPress, MomentNM: mPress},
		Viscous:  ForceParts{ForceN: fVisc, MomentNM: mVisc},
		Outcome:  j.solved.Outcome,
	}, nil
}

func readForceTriple(path string) (total, pressure, viscous domain.Point, err error) {
	if _, err := os.Stat(path); err != nil {
		return domain.Point{}, domain.Point{}, domain.Point{}, fmt.Errorf("file %q: %w", path, err)
	}
	rows, err := foamlog.NewTail(path).Next()
	if err != nil {
		return domain.Point{}, domain.Point{}, domain.Point{}, err
	}
	if len(rows) == 0 {
		return domain.Point{}, domain.Point{}, domain.Point{}, fmt.Errorf("file %q has 0 rows, expected at least 1 row of forces", path)
	}
	vals := rows[len(rows)-1].Values
	if len(vals) < 9 {
		return domain.Point{}, domain.Point{}, domain.Point{}, fmt.Errorf("file %q has %d values, expected 9 (total, pressure, viscous)", path, len(vals))
	}
	for i, v := range vals[:9] {
		if !isFinite(v) {
			return domain.Point{}, domain.Point{}, domain.Point{}, fmt.Errorf("file %q column %d is %v, expected finite numbers", path, i+1, v)
		}
	}
	return domain.Point(vals[0:3]), domain.Point(vals[3:6]), domain.Point(vals[6:9]), nil
}
