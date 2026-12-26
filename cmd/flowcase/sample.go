// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

// sample makes sections, streamlines, and wall forces from the last result of a study.
func (t tool) sample(ctx context.Context, args arguments) verdict {
	s, err := readStudy(args.files[0])
	if err != nil {
		return refused(exitRefused, err)
	}
	engine, folder, refusal := t.engineFor(ctx, args, s.ID)
	if refusal != nil {
		return *refusal
	}
	return t.takeAllSamples(ctx, engine, s, args, folder)
}

func (t tool) takeAllSamples(ctx context.Context, engine pipeline.Engine, s study.Study, args arguments, folder string) verdict {
	req := casegen.SampleRequest{Planes: args.planes, Streamlines: args.streamlines, Fields: []string{"p", "U"}}
	var samples pipeline.Samples
	if len(args.planes)+len(args.streamlines) > 0 || len(args.forces) == 0 {
		var err error
		if samples, err = engine.TakeSamples(ctx, s, req); err != nil {
			return sampleFaultVerdict(err)
		}
	}
	var forces []pipeline.Force
	if len(args.forces) > 0 {
		var err error
		if forces, err = engine.Forces(ctx, s, args.forces); err != nil {
			return sampleFaultVerdict(err)
		}
	}
	return t.sampleVerdict(s, req, samples, forces, folder)
}

// sampleVerdict has the exit code of the last run, and it tells what makes the samples
// less than a final result.
func (t tool) sampleVerdict(s study.Study, req casegen.SampleRequest, samples pipeline.Samples, forces []pipeline.Force, folder string) verdict {
	body, err := sampleValues(s, req, samples, forces)
	if err != nil {
		return refused(exitFailed, err)
	}
	body.CaseFolder = folder
	if body.Outcome != pipeline.Complete {
		fmt.Fprintf(t.stderr, "the last run is %s: the samples are not a final result\n", body.Outcome)
	}
	for _, warning := range body.Warnings {
		fmt.Fprintf(t.stderr, "warning: %s\n", warning)
	}
	return verdict{code: outcomeCode(body.Outcome), body: body}
}

func sampleFaultVerdict(err error) verdict {
	var refusal pipeline.NotReadyError
	if errors.As(err, &refusal) {
		return refused(exitRefused, err)
	}
	var fault pipeline.SampleError
	if errors.As(err, &fault) {
		return refused(outcomeCode(fault.Report.Outcome), err)
	}
	return refused(exitFailed, err)
}

func sampleValues(s study.Study, req casegen.SampleRequest, samples pipeline.Samples, forces []pipeline.Force) (sampleResult, error) {
	outcome := samples.Outcome
	if outcome == "" && len(forces) > 0 {
		outcome = forces[0].Outcome
	}
	body := sampleResult{
		Outcome: outcome, Planes: []planeResult{}, Streamlines: []streamlineResult{},
		Forces: forceResults(forces), Warnings: append([]string{}, samples.Warnings...),
	}
	for _, p := range req.Planes {
		plane, err := planeValues(s, samples.Shapes[p.Name])
		if err != nil {
			return sampleResult{}, fmt.Errorf("plane %q: %w", p.Name, err)
		}
		plane.Name, plane.File = p.Name, samples.Files[p.Name]
		body.Planes = append(body.Planes, plane)
	}
	for _, l := range req.Streamlines {
		body.Streamlines = append(body.Streamlines, streamlineValues(l.Name, samples.Files[l.Name], samples.Shapes[l.Name]))
	}
	return body, nil
}

func forceResults(forces []pipeline.Force) []forceResult {
	out := make([]forceResult, len(forces))
	for i, f := range forces {
		out[i] = forceResult{
			Name:     f.Name,
			Total:    forcePartsResult{ForceN: f.Total.ForceN, MomentNM: f.Total.MomentNM},
			Pressure: forcePartsResult{ForceN: f.Pressure.ForceN, MomentNM: f.Pressure.MomentNM},
			Viscous:  forcePartsResult{ForceN: f.Viscous.ForceN, MomentNM: f.Viscous.MomentNM},
		}
	}
	return out
}

func planeValues(s study.Study, shape vtp.PolyData) (planeResult, error) {
	speed, err := shape.Magnitude("U")
	if err != nil {
		return planeResult{}, err
	}
	shape.Fields = append(slices.Clip(shape.Fields), speed)
	pressure, pressureErr := shape.AreaMean("p")
	meanSpeed, speedErr := shape.AreaMean(speed.Name)
	reference, referenceErr := casegen.ReferencePressurePa(s)
	if err := errors.Join(pressureErr, speedErr, referenceErr); err != nil {
		return planeResult{}, err
	}
	plane := planeResult{AreaM2: shape.Area(), MeanSpeedMS: meanSpeed, MaxSpeedMS: slices.Max(speed.Values),
		MeanPressurePa: casegen.StudyPressurePa(pressure, s.Fluid.DensityKgM3, reference)}
	if math.IsInf(plane.MeanPressurePa, 0) {
		return planeResult{}, fmt.Errorf("mean pressure %g Pa: expected a finite number", plane.MeanPressurePa)
	}
	return plane, nil
}

// streamlineValues counts only the lines with a length.
func streamlineValues(name, file string, shape vtp.PolyData) streamlineResult {
	lengths := slices.DeleteFunc(shape.LineLengths(), func(length float64) bool { return !(length > 0) })
	return streamlineResult{Name: name, File: file, Lines: len(lengths), LongestM: slices.Max(lengths)}
}
