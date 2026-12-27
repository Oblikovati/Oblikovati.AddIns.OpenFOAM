// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

const (
	// defaultCells is the number of cells across the opening of study.New.
	defaultCells = 12
	// usualFacets is the number of facets around the bore of the usual pipe. A host
	// gives approximately this number.
	usualFacets = 64
	// accuracy is the limit of plan 1 for a value with an analytic solution.
	accuracy = 0.05
)

// The analytic values of the usual pipe: D = 10 mm, L = 100 mm, U = 2 mm/s, water.
// The pressure gradient is 32 nu U / D2 = 6.4e-4 m/s2, and the sections are 30 mm
// from each other.
const (
	wantDropPa   = 0.0191654
	wantCenterMS = 0.004
	wantAreaM2   = 7.854e-5
)

// pipeCase is a pipe with a flow of the Reynolds number 20. factor changes all
// lengths, and the velocity by its inverse.
func pipeCase(id string, cells, facets int, factor float64) flowCase {
	snap := flowtest.PipeSnapshot(0.010*factor, 0.014*factor, 0.100*factor, facets)
	s := flowtest.PipeStudy(snap)
	s.ID, s.Mesh.CellsAcrossOpening = id, cells
	s.Conditions[0].Value.Value *= factor // the area by factor squared, the velocity by 1/factor
	return flowCase{study: s, snap: snap, ranks: ranksUpTo(4)}
}

var usualPipes = map[int]solved{}

// usualPipe solves the pipe one time for all tests. They only read its result, or
// add samples, which change no file of the run.
func usualPipe(t *testing.T, cells int) solved {
	t.Helper()
	if run, known := usualPipes[cells]; known {
		return run
	}
	run := pipeCase(fmt.Sprintf("pipe-%d", cells), cells, usualFacets, 1).run(t)
	run.mustBe(t, pipeline.Complete)
	usualPipes[cells] = run
	return run
}

// pipeValues are the values of a pipe with an analytic solution.
type pipeValues struct{ dropPa, centerMS, areaM2, maxMS float64 }

// sample makes sections and streamlines of a solved case.
func (s solved) sample(t *testing.T, req casegen.SampleRequest) map[string]vtp.PolyData {
	t.Helper()
	ctx, cancel := testContext(t)
	defer cancel()
	if len(req.Fields) == 0 {
		req.Fields = []string{casegen.FieldPressure, casegen.FieldVelocity}
	}
	shapes, err := s.engine.Sample(ctx, s.study.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	return shapes
}

// pipeValues reads the sections at 50 % and 80 % of the length. The flow there is
// developed: the entry length is approximately 1.7 diameters.
func (s solved) pipeValues(t *testing.T, lengthM float64) pipeValues {
	t.Helper()
	plane := func(name string, x float64) casegen.PlaneSample {
		return casegen.PlaneSample{Name: name, Origin: domain.Point{x, 0, 0}, Normal: domain.Point{1, 0, 0}}
	}
	shapes := s.sample(t, casegen.SampleRequest{Planes: []casegen.PlaneSample{plane("first", 0.5*lengthM), plane("second", 0.8*lengthM)}})
	first, second := shapes["first"], shapes["second"]
	drop := areaMean(t, first, "p") - areaMean(t, second, "p")
	return pipeValues{
		dropPa:   casegen.PressurePa(drop, s.study.Fluid.DensityKgM3),
		centerMS: speedOnAxis(t, first), areaM2: first.Area(), maxMS: largestSpeed(t, first),
	}
}

func areaMean(t *testing.T, shape vtp.PolyData, field string) float64 {
	t.Helper()
	mean, err := shape.AreaMean(field)
	if err != nil {
		t.Fatal(err)
	}
	return mean
}

func speeds(t *testing.T, shape vtp.PolyData) []float64 {
	t.Helper()
	speed, err := shape.Magnitude("U")
	if err != nil {
		t.Fatal(err)
	}
	return speed.Values
}

func largestSpeed(t *testing.T, shape vtp.PolyData) float64 {
	t.Helper()
	largest := 0.0
	for _, v := range speeds(t, shape) {
		largest = max(largest, v)
	}
	return largest
}

// speedOnAxis interpolates in the triangle of a section that the x axis goes
// through. The point that is nearest to the axis can be a half cell from it.
func speedOnAxis(t *testing.T, section vtp.PolyData) float64 {
	t.Helper()
	speed := speeds(t, section)
	for _, corners := range section.Triangles {
		a, b, c := section.Points[corners[0]], section.Points[corners[1]], section.Points[corners[2]]
		u, v, w := b[1]*c[2]-c[1]*b[2], c[1]*a[2]-a[1]*c[2], a[1]*b[2]-b[1]*a[2]
		total := u + v + w
		if total != 0 && u/total >= 0 && v/total >= 0 && w/total >= 0 {
			return (u*speed[corners[0]] + v*speed[corners[1]] + w*speed[corners[2]]) / total
		}
	}
	t.Fatalf("no triangle of %d has the x axis in it", len(section.Triangles))
	return 0
}

// off is the difference to the expected value as a part of it.
func off(got, want float64) float64 { return (got - want) / want }

func checkNear(t *testing.T, name string, got, want, limit float64) {
	t.Helper()
	t.Logf("%s: %.6g, expected %.6g, difference %+.2f %%", name, got, want, 100*off(got, want))
	if !(math.Abs(off(got, want)) <= limit) {
		t.Errorf("%s: got %g, want %g within %g %%", name, got, want, 100*limit)
	}
}

func TestLaminarPipePressureGradient(t *testing.T) {
	got := usualPipe(t, 24).pipeValues(t, 0.100)
	checkNear(t, "pressure drop in Pa", got.dropPa, wantDropPa, accuracy)
	checkNear(t, "center velocity in m/s", got.centerMS, wantCenterMS, accuracy)
}

// TestDefaultMeshIsAccurate has the mesh of study.New. Its core cells are one level
// coarser than the cells at the surface, so 12 cells are not on the diameter.
func TestDefaultMeshIsAccurate(t *testing.T) {
	run := usualPipe(t, defaultCells)
	if want := study.New("S1", "Pipe").Mesh; !reflect.DeepEqual(run.study.Mesh, want) {
		t.Fatalf("the mesh request is %+v, want the default %+v", run.study.Mesh, want)
	}
	got := run.pipeValues(t, 0.100)
	checkNear(t, "pressure drop in Pa", got.dropPa, wantDropPa, accuracy)
	checkNear(t, "center velocity in m/s", got.centerMS, wantCenterMS, accuracy)
	// The live tests of the desktop compare their pipe with this value.
	checkNear(t, "pressure drop from the inlet to the outlet in Pa", run.value(t, "pressureDrop"), flowtest.PipeInletPressure*run.study.Fluid.DensityKgM3, accuracy)
}

// TestFineCoreOfTheDefaultMesh has 12 cells of the surface size on the diameter. It
// measures the value of a finer core, for the text of feature F06.1.
func TestFineCoreOfTheDefaultMesh(t *testing.T) {
	c := pipeCase("pipe-fine-core", defaultCells, usualFacets, 1)
	c.study.Mesh.SurfaceLevel = 0
	run := c.run(t)
	run.mustBe(t, pipeline.Complete)
	got := run.pipeValues(t, 0.100)
	checkNear(t, "pressure drop in Pa", got.dropPa, wantDropPa, accuracy)
	checkNear(t, "center velocity in m/s", got.centerMS, wantCenterMS, accuracy)
}

// TestPipeConvergesWithTheMesh has 256 facets around the bore. With 64 facets the
// bore is 0.16 % smaller than the circle of the analytic value, and this difference
// does not go away with a finer mesh.
//
// The usual core is one level coarser than the surface. The second series has one cell
// size, and thus shows the part of the error that comes from the change of the level.
func TestPipeConvergesWithTheMesh(t *testing.T) {
	checkConvergence(t, 1, 12, 24, 48)
	checkConvergence(t, 0, 12, 24)
}

func checkConvergence(t *testing.T, surfaceLevel int, series ...int) {
	t.Helper()
	before := math.Inf(1)
	for _, cells := range series {
		id := fmt.Sprintf("round-%d-level-%d", cells, surfaceLevel)
		c := pipeCase(id, cells, 256, 1)
		c.study.Mesh.SurfaceLevel, c.study.Mesh.MaxCells = surfaceLevel, 10_000_000
		c.ranks = ranksUpTo(8)
		run := c.run(t)
		run.mustBe(t, pipeline.Complete)
		got := run.pipeValues(t, 0.100)
		checkNear(t, id+": center velocity in m/s", got.centerMS, wantCenterMS, accuracy)
		checkNear(t, id+": pressure drop in Pa", got.dropPa, wantDropPa, accuracy)
		fault := math.Abs(off(got.dropPa, wantDropPa))
		if !(fault < before) {
			t.Errorf("%s: the error of the pressure drop is %.3g %%, want less than the %.3g %% of the coarser mesh", id, 100*fault, 100*before)
		}
		before = fault
	}
}

// TestSmallPipe finds limits with a unit: a pipe of 10 mm with a bore of 1 mm has
// the same Reynolds number and 100 times the pressure.
func TestSmallPipe(t *testing.T) {
	run := pipeCase("pipe-small", defaultCells, usualFacets, 0.1).run(t)
	run.mustBe(t, pipeline.Complete)
	got := run.pipeValues(t, 0.010)
	checkNear(t, "pressure drop in Pa", got.dropPa, 100*wantDropPa, accuracy)
	checkNear(t, "center velocity in m/s", got.centerMS, 10*wantCenterMS, accuracy)
}
