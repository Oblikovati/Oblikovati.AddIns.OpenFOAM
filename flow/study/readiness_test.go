// SPDX-License-Identifier: GPL-3.0-or-later

package study_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/study"
)

// pipeStudy is a complete study: a water pipe with one inlet and one outlet.
func pipeStudy() study.Study {
	s := study.New("S1", "Pipe")
	s.Fluid = study.Fluid{Name: "water", DensityKgM3: 998.2, KinematicViscosityM2S: 1e-6}
	in, out := s.AddOpening("end-0", 1), s.AddOpening("end-1", 1)
	s.Conditions = []study.Condition{
		{ID: "inlet", Kind: study.ConditionVelocityInlet, Patch: in, Value: study.Quantity{Value: 0.1, Unit: "m/s"}},
		{ID: "outlet", Kind: study.ConditionPressureOutlet, Patch: out, Value: study.Quantity{Unit: "Pa"}},
	}
	return s
}

// summaries gives "code target" for each finding.
func summaries(findings []study.Finding) []string {
	var out []string
	for _, f := range findings {
		out = append(out, f.Code+" "+f.Target)
	}
	return out
}

type checkCase struct {
	name   string
	change func(s *study.Study)
	want   []string
}

var checkCases = []checkCase{
	{"complete", func(*study.Study) {}, nil},
	{"no fluid", func(s *study.Study) { s.Fluid = study.Fluid{} }, []string{"fluid.missing fluid"}},
	{"infinite viscosity", func(s *study.Study) { s.Fluid.KinematicViscosityM2S = math.Inf(1) },
		[]string{"fluid.missing fluid"}},
	{"no opening", func(s *study.Study) { s.Openings, s.Conditions = nil, nil },
		[]string{"opening.noInlet openings", "opening.noOutlet openings"}},
	{"only an outlet", func(s *study.Study) {
		s.RemoveOpening("L0001")
		s.Conditions = s.Conditions[1:]
	}, []string{"opening.noInlet openings"}},
	{"only an inlet", func(s *study.Study) {
		s.RemoveOpening("L0002")
		s.Conditions = s.Conditions[:1]
	}, []string{"opening.noOutlet openings"}},
	{"only an opening without a condition", func(s *study.Study) {
		s.RemoveOpening("L0002")
		s.Conditions = nil
	}, []string{"condition.missing L0001", "opening.tooFew openings"}},
	{"an inlet and an opening without a condition", func(s *study.Study) { s.Conditions = s.Conditions[:1] },
		[]string{"condition.missing L0002"}},
	{"opening without condition", func(s *study.Study) { s.AddOpening("end-2", 1) },
		[]string{"condition.missing L0003"}},
	{"wall on an opening", func(s *study.Study) { s.Conditions[0].Kind = study.ConditionSlipWall },
		[]string{"condition.missing L0001", "condition.wrongPatchKind inlet"}},
	{"flow condition on a wall face", func(s *study.Study) {
		addCondition(s, "leak", s.BindFace("side"))
		s.Conditions[2].Kind = study.ConditionVelocityInlet
	}, []string{"condition.wrongPatchKind leak"}},
	{"two conditions on a patch", func(s *study.Study) {
		addCondition(s, "second", "L0001")
		s.Conditions[2].Kind = study.ConditionVelocityInlet
	}, []string{"condition.duplicate L0001"}},
	{"two conditions with one ID", func(s *study.Study) { addCondition(s, "inlet", s.BindFace("side")) },
		[]string{"condition.duplicate inlet"}},
	{"unknown patch", func(s *study.Study) { addCondition(s, "lost", "L0099") },
		[]string{"condition.unknownPatch lost"}},
	{"wall on a face", func(s *study.Study) {
		addCondition(s, "slip", s.BindFace("side"))
		s.Conditions[2] = study.Condition{ID: "slip", Kind: study.ConditionSlipWall, Patch: "F0001"}
	}, nil},
	{"moving wall on a face", func(s *study.Study) { addCondition(s, "belt", s.BindFace("side")) }, nil},
	{"moving wall without direction", func(s *study.Study) {
		addCondition(s, "belt", s.BindFace("side"))
		s.Conditions[2].Direction = [3]float64{}
	}, []string{"condition.direction belt"}},
	{"direction not a number", func(s *study.Study) { s.Conditions[0].Direction[1] = math.NaN() },
		[]string{"condition.direction inlet"}},
	{"direction infinite", func(s *study.Study) { s.Conditions[0].Direction[2] = math.Inf(-1) },
		[]string{"condition.direction inlet"}},
	{"wrong unit", func(s *study.Study) { s.Conditions[0].Value.Unit = "bar" },
		[]string{"condition.unit inlet"}},
	{"unknown kind", func(s *study.Study) {
		addCondition(s, "odd", s.BindFace("side"))
		s.Conditions[2].Kind = "fan"
	}, []string{"condition.unit odd"}},
	{"no pressure", func(s *study.Study) {
		s.Conditions[1].Kind = study.ConditionVelocityInlet
		s.Conditions[1].Value = study.Quantity{Value: 0.1, Unit: "m/s"}
	}, []string{"pressure.noReference openings"}},
	{"inlet speed of 0", func(s *study.Study) { s.Conditions[0].Value.Value = 0 },
		[]string{"condition.notPositive inlet"}},
	{"inlet speed below 0", func(s *study.Study) { s.Conditions[0].Value.Value = -0.1 },
		[]string{"condition.notPositive inlet"}},
	{"inlet flow of 0", func(s *study.Study) {
		s.Conditions[0].Kind, s.Conditions[0].Value = study.ConditionFlowRateInlet, study.Quantity{Unit: "l/min"}
	}, []string{"condition.notPositive inlet"}},
	{"inlet flow below 0", func(s *study.Study) {
		s.Conditions[0].Kind, s.Conditions[0].Value = study.ConditionFlowRateInlet, study.Quantity{Value: -2, Unit: "l/min"}
	}, []string{"condition.notPositive inlet"}},
	{"pressures below 0", func(s *study.Study) { // relative to the air, for example at a suction pump
		s.Conditions[0].Kind, s.Conditions[0].Value = study.ConditionTotalPressureInlet, study.Quantity{Value: -1, Unit: "kPa"}
		s.Conditions[1].Value.Value = -2000
	}, nil},
	{"moving wall that stands", func(s *study.Study) {
		addCondition(s, "belt", s.BindFace("side"))
		s.Conditions[2].Value.Value = 0
	}, nil},
	{"moving wall against its direction", func(s *study.Study) {
		addCondition(s, "belt", s.BindFace("side"))
		s.Conditions[2].Value.Value = -5
	}, nil},
	{"total pressure is a reference", func(s *study.Study) {
		s.Conditions[1].Kind = study.ConditionTotalPressureInlet
	}, nil},
	{"fluid body", func(s *study.Study) { s.Domain = study.DomainFluidBody }, nil},
	{"unknown domain", func(s *study.Study) { s.Domain = "external" }, []string{"domain.unknown domain"}},
	{"wall of a bore with an opening at its end", func(s *study.Study) {
		s.BindFace("bore")
		addCondition(s, "out", s.AddOpening("bore", 0))
		s.Conditions[2].Kind = study.ConditionVelocityInlet
	}, nil},
	{"face is a wall and an opening", func(s *study.Study) {
		s.Domain = study.DomainFluidBody
		s.BindFace("cap")
		s.AddOpening("cap", 0)
		addCondition(s, "cap-out", "L0003")
		s.Conditions[2].Kind = study.ConditionVelocityInlet
	}, []string{"face.bothRoles F0001"}},
	{"face with a wall ID and a hole", func(s *study.Study) { s.BindFace("end-0") }, nil},
}

func TestCheck(t *testing.T) {
	for _, c := range checkCases {
		s := pipeStudy()
		c.change(&s)
		if got := summaries(study.Check(s)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAnInletWithoutFlowNamesItsValue(t *testing.T) {
	s := pipeStudy()
	s.Conditions[0].Value = study.Quantity{Value: -20, Unit: "mm/s"}
	found := study.Check(s)
	if len(found) != 1 || !strings.Contains(found[0].Message, "-20 mm/s") || !strings.Contains(found[0].Message, "above 0") {
		t.Fatalf("got the findings %+v, want one with the value -20 mm/s and what is expected", found)
	}
}

func TestConditionGivesItsValueInSI(t *testing.T) {
	for _, c := range []struct {
		kind  study.ConditionKind
		value study.Quantity
		want  float64
	}{
		{study.ConditionFlowRateInlet, study.Quantity{Value: 2, Unit: "l/s"}, 2e-3},
		{study.ConditionVelocityInlet, study.Quantity{Value: 2, Unit: "mm/s"}, 2e-3},
		{study.ConditionTotalPressureInlet, study.Quantity{Value: 2, Unit: "bar"}, 2e5},
		{study.ConditionPressureOutlet, study.Quantity{Value: 2, Unit: "kPa"}, 2e3},
		{study.ConditionMovingWall, study.Quantity{Value: 2, Unit: "m/s"}, 2},
		{study.ConditionSlipWall, study.Quantity{Value: 2, Unit: "no unit"}, 0},
	} {
		if got, err := (study.Condition{ID: "c", Kind: c.kind, Value: c.value}).SI(); err != nil || got != c.want {
			t.Errorf("%s: got %g and %v, want %g", c.kind, got, err, c.want)
		}
	}
	for _, c := range []study.Condition{
		{ID: "odd", Kind: "fan"},
		{ID: "odd", Kind: study.ConditionPressureOutlet, Value: study.Quantity{Value: 1, Unit: "m/s"}},
	} {
		if _, err := c.SI(); err == nil || !strings.Contains(err.Error(), "odd") {
			t.Errorf("%+v: got %v, want an error with the condition ID", c, err)
		}
	}
}

func addCondition(s *study.Study, id string, patch study.PatchID) {
	s.Conditions = append(s.Conditions, study.Condition{ID: id, Kind: study.ConditionMovingWall, Patch: patch,
		Value: study.Quantity{Value: 1, Unit: "m/s"}, Direction: [3]float64{1, 0, 0}})
}

func TestCheckFindsEachStopValueOutOfRange(t *testing.T) {
	for _, c := range stopCases {
		s := pipeStudy()
		c.change(&s.Stop)
		want := []string{"stop.range " + c.target}
		if got := summaries(study.Check(s)); !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}
}

var stopCases = []struct {
	target string
	change func(r *study.StopRules)
}{
	{"stop.maxIterations", func(r *study.StopRules) { r.MaxIterations = 0 }},
	{"stop.stableWindow", func(r *study.StopRules) { r.StableWindow = 0 }},
	{"stop.residualTarget", func(r *study.StopRules) { r.ResidualTarget = 0 }},
	{"stop.residualTarget", func(r *study.StopRules) { r.ResidualTarget = math.NaN() }},
	{"stop.stableTolerance", func(r *study.StopRules) { r.StableTolerance = 1 }},
	{"stop.stableTolerance", func(r *study.StopRules) { r.StableTolerance = math.Inf(1) }},
}

func TestVelocityRelaxationRangeCheck(t *testing.T) {
	for _, valid := range []float64{0, 0.1, 0.7, 1} {
		s := pipeStudy()
		s.Stop.VelocityRelaxation = valid
		if got := study.Check(s); len(got) != 0 {
			t.Errorf("velocityRelaxation %v: got findings %+v, want none", valid, got)
		}
	}
	for _, invalid := range []float64{-0.1, 1.01, math.NaN(), math.Inf(1), math.Inf(-1)} {
		s := pipeStudy()
		s.Stop.VelocityRelaxation = invalid
		want := []string{"stop.range stop.velocityRelaxation"}
		if got := summaries(study.Check(s)); !slices.Equal(got, want) {
			t.Errorf("velocityRelaxation %v: got %v, want %v", invalid, got, want)
		}
	}
}

func TestCheckMessagesNameTheExpectedForm(t *testing.T) {
	s := pipeStudy()
	s.Domain = "external"
	addCondition(&s, "odd", s.BindFace("side"))
	s.Conditions[2].Kind = "fan"
	s.Conditions[0].Kind = study.ConditionSlipWall
	var messages strings.Builder
	for _, f := range study.Check(s) {
		messages.WriteString(f.Message + "\n")
	}
	for _, part := range []string{"internal, fluidBody", "flowRateInlet, massFlowInlet, velocityInlet, totalPressureInlet",
		"pressureOutlet, flowRateOutlet, massFlowOutlet, slipWall, movingWall", "L0001", "slipWall", "expected a face patch"} {
		if !strings.Contains(messages.String(), part) {
			t.Errorf("messages %q: want %q", messages.String(), part)
		}
	}
}

func TestCheckFindsEachMeshValueOutOfRange(t *testing.T) {
	cases := []struct {
		target string
		change func(m *study.MeshRequest)
	}{
		{"mesh.cellsAcrossOpening", func(m *study.MeshRequest) { m.CellsAcrossOpening = 3 }},
		{"mesh.surfaceLevel", func(m *study.MeshRequest) { m.SurfaceLevel = -1 }},
		{"mesh.layers", func(m *study.MeshRequest) { m.Layers = 21 }},
		{"mesh.layerGrowth", func(m *study.MeshRequest) { m.LayerGrowth = 0.9 }},
		{"mesh.layerGrowth", func(m *study.MeshRequest) { m.LayerGrowth = math.NaN() }},
		{"mesh.maxCells", func(m *study.MeshRequest) { m.MaxCells = 0 }},
	}
	for _, c := range cases {
		s := pipeStudy()
		c.change(&s.Mesh)
		want := []string{"mesh.range " + c.target}
		if got := summaries(study.Check(s)); !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}
}

func TestCheckSortsByCodeThenTarget(t *testing.T) {
	s := pipeStudy()
	s.Fluid = study.Fluid{}
	s.AddOpening("end-3", 1)
	s.AddOpening("end-2", 1)
	s.Openings[2], s.Openings[3] = s.Openings[3], s.Openings[2]
	want := []string{"condition.missing L0003", "condition.missing L0004", "fluid.missing fluid"}
	if got := summaries(study.Check(s)); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

var regimeCases = []struct {
	kind  study.ConditionKind
	value study.Quantity
	want  []string
}{
	{study.ConditionVelocityInlet, study.Quantity{Value: 0.1, Unit: "m/s"}, nil},
	{study.ConditionVelocityInlet, study.Quantity{Value: 1, Unit: "m/s"}, []string{"regime.turbulent inlet"}},
	{study.ConditionVelocityInlet, study.Quantity{Value: -1, Unit: "m/s"}, []string{"regime.turbulent inlet"}},
	{study.ConditionFlowRateInlet, study.Quantity{Value: 7.853981633974483e-6, Unit: "m3/s"}, nil},
	{study.ConditionFlowRateInlet, study.Quantity{Value: 7.853981633974483e-5, Unit: "m3/s"},
		[]string{"regime.turbulent inlet"}},
	{study.ConditionTotalPressureInlet, study.Quantity{Value: 5, Unit: "bar"}, nil},
}

func TestCheckRegime(t *testing.T) {
	diameter := map[study.PatchID]float64{"L0001": 0.010}
	area := map[study.PatchID]float64{"L0001": math.Pi * 0.010 * 0.010 / 4}
	for _, c := range regimeCases {
		s := pipeStudy()
		s.Conditions[0].Kind, s.Conditions[0].Value = c.kind, c.value
		if got := summaries(study.CheckRegime(s, diameter, area)); !slices.Equal(got, c.want) {
			t.Errorf("%s %v: got %v, want %v", c.kind, c.value, got, c.want)
		}
	}
}

var noGeometryCases = []struct {
	name           string
	kind           study.ConditionKind
	diameter, area float64
	want           []string
}{
	{"velocity without diameter", study.ConditionVelocityInlet, 0, 1e-4, []string{"regime.noGeometry L0001"}},
	{"velocity needs no area", study.ConditionVelocityInlet, 0.01, 0, nil},
	{"flow without diameter", study.ConditionFlowRateInlet, 0, 1e-4, []string{"regime.noGeometry L0001"}},
	{"flow without area", study.ConditionFlowRateInlet, 0.01, 0, []string{"regime.noGeometry L0001"}},
	{"diameter not a number", study.ConditionVelocityInlet, math.NaN(), 1e-4, []string{"regime.noGeometry L0001"}},
	{"negative area", study.ConditionFlowRateInlet, 0.01, -1, []string{"regime.noGeometry L0001"}},
	{"pressure inlet needs none", study.ConditionTotalPressureInlet, 0, 0, nil},
}

func TestCheckRegimeReportsMissingGeometry(t *testing.T) {
	for _, c := range noGeometryCases {
		s := pipeStudy()
		s.Conditions[0].Kind = c.kind
		if c.kind == study.ConditionFlowRateInlet {
			s.Conditions[0].Value = study.Quantity{Value: 1e-6, Unit: "m3/s"}
		}
		diameter := map[study.PatchID]float64{"L0001": c.diameter}
		got := study.CheckRegime(s, diameter, map[study.PatchID]float64{"L0001": c.area})
		if !slices.Equal(summaries(got), c.want) {
			t.Errorf("%s: got %v, want %v", c.name, summaries(got), c.want)
		}
	}
	if got := study.CheckRegime(pipeStudy(), nil, nil); !slices.Equal(summaries(got), []string{"regime.noGeometry L0001"}) {
		t.Errorf("nil maps: got %v", got)
	}
}

func TestCheckRegimeNamesTheReynoldsNumber(t *testing.T) {
	s := pipeStudy()
	s.Conditions[0].Value.Value = 1
	got := study.CheckRegime(s, map[study.PatchID]float64{"L0001": 0.010}, nil)
	if len(got) != 1 || !strings.Contains(got[0].Message, "10000") || !strings.Contains(got[0].Message, "2000") {
		t.Fatalf("got %v, want a message with 10000 and 2000", got)
	}
}

func TestCheckInsidePointFiniteness(t *testing.T) {
	s := pipeStudy()
	finite := [3]float64{0.05, 0, 0}
	s.InsidePointM = &finite
	if got := study.Check(s); len(got) != 0 {
		t.Errorf("finite inside point: got findings %+v, want none", got)
	}
	nonFinite := [3]float64{0.05, math.Inf(1), 0}
	s.InsidePointM = &nonFinite
	if got := summaries(study.Check(s)); !slices.Equal(got, []string{"domain.insidePoint domain.insidePoint"}) {
		t.Errorf("infinite inside point: got %v, want domain.insidePoint", got)
	}
}
