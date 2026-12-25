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
	samples, err := engine.TakeSamples(ctx, s.ID, req)
	if err != nil {
		return sampleFaultVerdict(err)
	}
	return t.sampleVerdict(s, req, samples, folder)
}

// sampleVerdict refuses the result of a different study, because its pressures cannot
// be changed into Pa with the density and the reference pressure of this one.
func (t tool) sampleVerdict(s study.Study, req casegen.SampleRequest, samples pipeline.Samples, folder string) verdict {
	if samples.StudyDigest != s.Digest() {
		return refused(exitRefused, fmt.Errorf("the study %s has changed after its last run, expected the study of that run: run it again", s.ID))
	}
	body, err := sampleValues(s, req, samples)
	if err != nil {
		return refused(exitFailed, err)
	}
	body.CaseFolder = folder
	if samples.Outcome != pipeline.Complete {
		fmt.Fprintf(t.stderr, "the last run is %s: the samples are not a final result\n", samples.Outcome)
	}
	return verdict{code: exitComplete, body: body}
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
	body := sampleResult{Outcome: samples.Outcome, Planes: []planeResult{}, Streamlines: []streamlineResult{}}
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
	return plane, plane.checkFinite()
}

// checkFinite finds a value that has no JSON form.
func (p planeResult) checkFinite() error {
	for _, v := range []float64{p.AreaM2, p.MeanPressurePa, p.MeanSpeedMS, p.MaxSpeedMS} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("the area is %g m2, the mean pressure %g Pa, the mean speed %g m/s, and the largest speed %g m/s, expected finite values",
				p.AreaM2, p.MeanPressurePa, p.MeanSpeedMS, p.MaxSpeedMS)
		}
	}
	return nil
}

// streamlineValues counts only the lines with a length.
func streamlineValues(name, file string, shape vtp.PolyData) streamlineResult {
	lengths := slices.DeleteFunc(shape.LineLengths(), func(length float64) bool { return !(length > 0) })
	return streamlineResult{Name: name, File: file, Lines: len(lengths), LongestM: slices.Max(lengths)}
}
