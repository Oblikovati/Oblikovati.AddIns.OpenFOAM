// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"fmt"
	"math"
	"reflect"
	"slices"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
	"oblikovati.org/flow/flow/vtp"
)

const (
	wallsSample         = "walls"
	sayMissingOpening   = "The opening was removed from the study."
	sayMissingDirection = "The section has no direction."
	sayMissingStart     = "The streamline set has no opening."
)

type viewKind int

const (
	viewWalls viewKind = iota
	viewSection
	viewStream
	viewProbe
)

type sampleKey struct {
	id    string
	shear bool
}

type viewTarget struct {
	id      string
	kind    viewKind
	shear   bool
	section studybook.Section
	stream  studybook.Stream
	probe   studybook.Probe
}

type cachedSample struct {
	target   viewTarget
	shape    vtp.PolyData
	warnings []string
}

func (t viewTarget) key() sampleKey { return sampleKey{id: t.id, shear: t.shear} }

func (t viewTarget) sameRequest(other viewTarget) bool {
	return t.id == other.id && t.kind == other.kind && t.shear == other.shear &&
		t.section == other.section &&
		t.stream.Opening == other.stream.Opening &&
		t.stream.Count == other.stream.Count &&
		slices.Equal(t.stream.PointsM, other.stream.PointsM) &&
		t.probe.ID == other.probe.ID &&
		t.probe.AtM == other.probe.AtM &&
		t.probe.Normal == other.probe.Normal &&
		t.probe.OnWall == other.probe.OnWall
}

func (t viewTarget) request(surfaceCellM float64) casegen.SampleRequest {
	if t.kind == viewProbe {
		return probePlaneRequest(t.probe, surfaceCellM)
	}
	fields := []string{casegen.FieldPressure, casegen.FieldVelocity}
	if t.shear {
		fields = []string{casegen.FieldShear}
	}
	switch t.kind {
	case viewSection:
		return casegen.SampleRequest{Planes: []casegen.PlaneSample{t.planeSample()}, Fields: fields}
	case viewStream:
		return casegen.SampleRequest{Streamlines: []casegen.StreamlineSample{streamRequest(t.id, t.stream)}, Fields: fields}
	default:
		return casegen.SampleRequest{Patches: []casegen.PatchSample{{Name: t.id}}, Fields: fields}
	}
}

func (t viewTarget) planeSample() casegen.PlaneSample {
	return casegen.PlaneSample{
		Name:   t.id,
		Origin: domain.Point(t.section.AtM),
		Normal: domain.Point(t.section.Normal),
		SizeM:  t.section.SizeM,
	}
}

func streamRequest(id string, st studybook.Stream) casegen.StreamlineSample {
	l := casegen.StreamlineSample{Name: id, Count: st.Count}
	switch {
	case st.Opening != "":
		l.FromPatch = st.Opening
	case len(st.PointsM) == 1:
		p := domain.Point(st.PointsM[0])
		l.At, l.Count = &p, 1
	case len(st.PointsM) == 2:
		line := [2]domain.Point{domain.Point(st.PointsM[0]), domain.Point(st.PointsM[1])}
		l.Line = &line
	}
	return l
}

func staticMissingViews(views studybook.Views, of study.Study) map[string]string {
	var missing map[string]string
	mark := func(id, reason string) {
		if reason == "" {
			return
		}
		if missing == nil {
			missing = map[string]string{}
		}
		missing[id] = reason
	}
	for _, sec := range views.Sections {
		if sec.Normal == ([3]float64{}) {
			mark(sec.ID, sayMissingDirection)
		}
	}
	for _, st := range views.Streams {
		mark(st.ID, streamMissingReason(st, of))
	}
	return missing
}

func streamMissingReason(st studybook.Stream, of study.Study) string {
	if st.Opening != "" {
		if !hasOpening(of, st.Opening) {
			return sayMissingOpening
		}
		return ""
	}
	if len(st.PointsM) == 1 || len(st.PointsM) == 2 {
		return ""
	}
	return sayMissingStart
}

func planTargets(views studybook.Views, of study.Study) (targets []viewTarget, missing map[string]string) {
	missing = staticMissingViews(views, of)
	qty := views.EffectiveQuantity()
	if !views.NoWalls {
		targets = append(targets, viewTarget{id: wallsSample, kind: viewWalls, shear: qty == studybook.Shear})
	}
	if qty == studybook.Shear {
		return targets, missing
	}
	for _, sec := range views.Sections {
		if missing[sec.ID] == "" {
			targets = append(targets, viewTarget{id: sec.ID, kind: viewSection, section: sec})
		}
	}
	for _, st := range views.Streams {
		if missing[st.ID] == "" {
			targets = append(targets, viewTarget{id: st.ID, kind: viewStream, stream: st})
		}
	}
	return targets, missing
}

// combinedTargets appends extra targets (such as probe samples) without duplicating keys.
func combinedTargets(visible, extra []viewTarget) []viewTarget {
	if len(extra) == 0 {
		return visible
	}
	seen := make(map[sampleKey]bool, len(visible))
	combined := slices.Clone(visible)
	for _, t := range visible {
		seen[t.key()] = true
	}
	for _, t := range extra {
		if !seen[t.key()] {
			seen[t.key()] = true
			combined = append(combined, t)
		}
	}
	return combined
}

func cloneViews(v studybook.Views) studybook.Views {
	copied := studybook.Views{
		Quantity: v.Quantity, NoWalls: v.NoWalls, Next: v.Next,
		Sections: slices.Clone(v.Sections), Probes: slices.Clone(v.Probes),
	}
	for _, st := range v.Streams {
		st.PointsM = slices.Clone(st.PointsM)
		copied.Streams = append(copied.Streams, st)
	}
	for _, fg := range v.Forces {
		fg.Walls = slices.Clone(fg.Walls)
		copied.Forces = append(copied.Forces, fg)
	}
	return copied
}

// resultPicture holds the built graphics and legend for one run and quantity.
type resultPicture struct {
	run     studybook.RunSummary
	shown   picture.Shown
	bounds  []float64 // unreduced [min, max] across all layers
	reduced bool
	content drawing
}

// sameRun compares two runs while ignoring ViewValues, which are added after the solve.
func sameRun(a, b studybook.RunSummary) bool {
	a.ViewValues, b.ViewValues = nil, nil
	return reflect.DeepEqual(a, b)
}

func (p *resultPicture) isOf(run *studybook.RunSummary) bool {
	return run != nil && sameRun(p.run, *run)
}

// rename updates only the words of the legend: the colors belong to the run.
func (p *resultPicture) rename(name string, f studybook.Freshness) {
	if p.content.legend == nil || p.shown.Study == name && p.shown.Freshness == f {
		return
	}
	p.shown.Study, p.shown.Freshness = name, f
	p.content.legend = new(picture.Legend(p.bounds, p.shown, p.reduced))
}

func buildPicture(run studybook.RunSummary, of study.Study, qty studybook.Quantity, targets []viewTarget, cache map[sampleKey]cachedSample) (*resultPicture, error) {
	if len(targets) == 0 {
		return &resultPicture{run: run}, nil
	}
	shown, refPa, unitPa, err := quantityShown(qty, of, run)
	if err != nil {
		return nil, err
	}
	layers, err := extractLayers(targets, cache, of, qty, unitPa, refPa)
	if err != nil {
		return nil, err
	}
	layers, shown = picture.Legible(layers, shown)
	graphics, legend, err := picture.Result(layers, shown, picture.Budget)
	if err != nil {
		return nil, err
	}
	bounds, reduced := layerSummary(layers)
	return &resultPicture{run: run, shown: shown, bounds: bounds, reduced: reduced, content: drawing{graphics, &legend}}, nil
}

func quantityShown(qty studybook.Quantity, of study.Study, run studybook.RunSummary) (shown picture.Shown, refPa, unitPa float64, err error) {
	shown = picture.Shown{Outcome: run.Outcome, Study: of.Name, BadMesh: run.Mesh.Cells > 0 && !run.Mesh.OK}
	switch qty {
	case studybook.Speed:
		shown.Title, shown.Unit = "Velocity", "m/s"
		return shown, 0, 1, nil
	case studybook.Shear:
		shown.Title, shown.Unit = "Wall shear stress", "Pa"
		return shown, 0, 1, nil
	default:
		shown.Title, shown.Unit = "Pressure", of.PressureUnit()
		if refPa, err = casegen.ReferencePressurePa(of); err != nil {
			return shown, 0, 0, err
		}
		if unitPa, err = study.PascalsOf(shown.Unit); err != nil {
			return shown, 0, 0, err
		}
		shown.Reference = refPa / unitPa
		return shown, refPa, unitPa, nil
	}
}

func extractLayers(targets []viewTarget, cache map[sampleKey]cachedSample, of study.Study, qty studybook.Quantity, unitPa, refPa float64) ([]picture.Layer, error) {
	layers := make([]picture.Layer, 0, len(targets))
	for _, t := range targets {
		sample, ok := cache[t.key()]
		if !ok {
			continue
		}
		values, err := fieldValues(sample.shape, of, qty, unitPa, refPa)
		if err != nil {
			return nil, err
		}
		layers = append(layers, picture.Layer{ID: t.id, Shape: sample.shape, Values: values})
	}
	return layers, nil
}

func fieldValues(shape vtp.PolyData, of study.Study, qty studybook.Quantity, unitPa, refPa float64) ([]float64, error) {
	switch qty {
	case studybook.Speed:
		return vectorMagnitudes(shape, casegen.FieldVelocity, 1)
	case studybook.Shear:
		return vectorMagnitudes(shape, casegen.FieldShear, of.Fluid.DensityKgM3)
	default:
		kinematic, err := pointField(shape, casegen.FieldPressure, 1)
		if err != nil {
			return nil, err
		}
		values := make([]float64, len(kinematic))
		for i, p := range kinematic {
			values[i] = casegen.StudyPressurePa(p, of.Fluid.DensityKgM3, refPa) / unitPa
		}
		return values, nil
	}
}

func vectorMagnitudes(shape vtp.PolyData, name string, scale float64) ([]float64, error) {
	raw, err := pointField(shape, name, 3)
	if err != nil {
		return nil, err
	}
	values := make([]float64, len(raw)/3)
	for i := range values {
		x, y, z := raw[3*i], raw[3*i+1], raw[3*i+2]
		values[i] = scale * math.Sqrt(x*x+y*y+z*z)
	}
	return values, nil
}

func pointField(shape vtp.PolyData, name string, components int) ([]float64, error) {
	field, err := shape.Field(name)
	if err != nil {
		return nil, err
	}
	if field.OnCells || field.Components != components {
		return nil, fmt.Errorf("the field %q has %d components (on cells: %v), expected %d for each point", field.Name, field.Components, field.OnCells, components)
	}
	return field.Values, nil
}

func layerSummary(layers []picture.Layer) (bounds []float64, reduced bool) {
	low, high := math.Inf(1), math.Inf(-1)
	items := 0
	for _, l := range layers {
		items += len(l.Shape.Triangles) + countLineSegments(l.Shape.Lines)
		if len(l.Values) > 0 {
			low, high = min(low, slices.Min(l.Values)), max(high, slices.Max(l.Values))
		}
	}
	return []float64{low, high}, items > picture.Budget
}

func countLineSegments(lines [][]int) int {
	total := 0
	for _, line := range lines {
		total += max(len(line)-1, 0)
	}
	return total
}
