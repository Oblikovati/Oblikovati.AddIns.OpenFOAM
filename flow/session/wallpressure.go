// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
	"oblikovati.org/flow/flow/vtp"
)

const (
	wallsSample   = "walls"
	fieldPressure = "p"
)

// wallSample makes the picture of the pressure on the walls of one solved study. Only its
// worker uses it after the start. The studio compares and cancels it, and only the studio uses
// asked.
type wallSample struct {
	key     runKey
	study   study.Study // shares no memory with the book
	run     studybook.RunSummary
	program foamrun.Runtime
	asked   bool // the user gave the command, possibly after the start
	cancel  context.CancelFunc
}

// wallPicture is the pressure on the walls with all that the legend says about it.
type wallPicture struct {
	run     studybook.RunSummary
	shown   picture.Shown
	reduced bool // the view has fewer triangles than the result
	content drawing
}

// take waits for the lock of the case and starts a program, so it runs in a worker.
func (w *wallSample) take(ctx context.Context, deps Deps) (*wallPicture, error) {
	store, err := openStore(deps.StoreRoot)
	if err != nil {
		return nil, err
	}
	engine := pipeline.Engine{Runtime: w.program, Window: deps.Window, Runner: deps.Runner, Store: store}
	samples, err := engine.TakeSamples(ctx, w.study, casegen.SampleRequest{
		Patches: []casegen.PatchSample{{Name: wallsSample}}, Fields: []string{fieldPressure},
	})
	if err == nil {
		err = w.isOfThisRun(deps.StoreRoot)
	}
	if err != nil {
		return nil, err
	}
	return w.pictureOf(samples)
}

// isOfThisRun compares the part. The engine compares the study, but a copy of a document has a
// study with the same ID, and the two have one case folder.
func (w *wallSample) isOfThisRun(storeRoot func() (string, error)) error {
	root, err := storeRoot()
	if err != nil {
		return err
	}
	report, found, err := pipeline.LastReport(root, w.study.ID)
	if err != nil || !found || report.Fingerprint != w.run.Fingerprint {
		return pipeline.NotReadyError{Cause: errors.Join(errors.New("the case is not that of the last run, expected a case of the same part"), err)}
	}
	return nil
}

func (w *wallSample) pictureOf(samples pipeline.Samples) (*wallPicture, error) {
	shape := samples.Shapes[wallsSample]
	shown, err := pressureOn(shape, w.study)
	if err != nil {
		return nil, err
	}
	shown.Outcome = samples.Outcome
	graphics, legend, err := picture.ResultSurface(shape, shown, picture.Budget)
	return &wallPicture{w.run, shown, len(shape.Triangles) > picture.Budget, drawing{graphics, &legend}}, err
}

// pressureOn changes the kinematic pressure of the case into that of the study.
func pressureOn(shape vtp.PolyData, s study.Study) (picture.Shown, error) {
	shown := picture.Shown{Title: "Pressure", Unit: s.PressureUnit(), Study: s.Name}
	kinematic, err := pointPressures(shape)
	if err != nil {
		return shown, err
	}
	referencePa, err := casegen.ReferencePressurePa(s)
	if err != nil {
		return shown, err
	}
	unitPa, err := study.Quantity{Value: 1, Unit: shown.Unit}.In(study.Pressure)
	if err != nil {
		return shown, err
	}
	shown.Reference = referencePa / unitPa
	for _, p := range kinematic {
		shown.Values = append(shown.Values, casegen.StudyPressurePa(p, s.Fluid.DensityKgM3, referencePa)/unitPa)
	}
	return picture.Legible(shown), nil
}

func pointPressures(shape vtp.PolyData) ([]float64, error) {
	field, err := shape.Field(fieldPressure)
	if err != nil {
		return nil, err
	}
	if field.OnCells || field.Components != 1 {
		return nil, fmt.Errorf("the field %q has %d components (on cells: %v), expected one number for each point", field.Name, field.Components, field.OnCells)
	}
	return field.Values, nil
}

// rename changes only the words of the legend: the colors belong to the run. It is quick, because
// the goroutine of the mailbox uses it.
func (p *wallPicture) rename(name string, f studybook.Freshness) {
	if p.shown.Study == name && p.shown.Freshness == f {
		return
	}
	p.shown.Study, p.shown.Freshness = name, f
	p.content.legend = new(picture.Legend(p.shown, p.reduced))
}
