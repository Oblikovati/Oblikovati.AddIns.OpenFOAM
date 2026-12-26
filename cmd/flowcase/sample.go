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

// sample makes sections and streamlines from the last result of a study.
func (t tool) sample(ctx context.Context, args arguments) verdict {
	s, err := readStudy(args.files[0])
	if err != nil {
		return refused(exitRefused, err)
	}
	engine, folder, refusal := t.engineFor(ctx, args, s.ID)
	if refusal != nil {
		return *refusal
	}
	req := casegen.SampleRequest{Planes: args.planes, Streamlines: args.streamlines, Fields: []string{"p", "U"}}
	samples, err := engine.TakeSamples(ctx, s, req)
	if err != nil {
		return sampleFaultVerdict(err)
	}
	return t.sampleVerdict(s, req, samples, folder)
}

// sampleVerdict has the exit code of the last run, and it tells what makes the samples
// less than a final result.
func (t tool) sampleVerdict(s study.Study, req casegen.SampleRequest, samples pipeline.Samples, folder string) verdict {
	body, err := sampleValues(s, req, samples)
	if err != nil {
		return refused(exitFailed, err)
	}
	body.CaseFolder = folder
	if samples.Outcome != pipeline.Complete {
		fmt.Fprintf(t.stderr, "the last run is %s: the samples are not a final result\n", samples.Outcome)
	}
	for _, warning := range samples.Warnings {
		fmt.Fprintf(t.stderr, "warning: %s\n", warning)
	}
	return verdict{code: outcomeCode(samples.Outcome), body: body}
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

func sampleValues(s study.Study, req casegen.SampleRequest, samples pipeline.Samples) (sampleResult, error) {
	body := sampleResult{Outcome: samples.Outcome, Planes: []planeResult{}, Streamlines: []streamlineResult{}, Warnings: append([]string{}, samples.Warnings...)}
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
