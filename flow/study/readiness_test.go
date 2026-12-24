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

func TestCheck(t *testing.T) {
	cases := []struct {
		name   string
		change func(s *study.Study)
		want   []string
	}{
		{"complete", func(*study.Study) {}, nil},
		{"no fluid", func(s *study.Study) { s.Fluid = study.Fluid{} }, []string{"fluid.missing fluid"}},
		{"infinite viscosity", func(s *study.Study) { s.Fluid.KinematicViscosityM2S = math.Inf(1) },
			[]string{"fluid.missing fluid"}},
		{"one opening", func(s *study.Study) {
			s.RemoveOpening("L0001")
			s.Conditions = s.Conditions[1:]
		}, []string{"opening.tooFew openings"}},
		{"opening without condition", func(s *study.Study) { s.AddOpening("end-2", 1) },
			[]string{"condition.missing L0003"}},
		{"wall on an opening", func(s *study.Study) { s.Conditions[0].Kind = study.ConditionSlipWall },
			[]string{"condition.missing L0001"}},
		{"two conditions on a patch", func(s *study.Study) { addCondition(s, "second", "L0001") },
			[]string{"condition.duplicate L0001"}},
		{"two conditions with one ID", func(s *study.Study) { addCondition(s, "inlet", s.BindFace("side")) },
			[]string{"condition.duplicate inlet"}},
		{"unknown patch", func(s *study.Study) { addCondition(s, "lost", "L0099") },
			[]string{"condition.unknownPatch lost"}},
		{"wall on a face", func(s *study.Study) {
			s.Conditions = append(s.Conditions, study.Condition{ID: "slip", Kind: study.ConditionSlipWall, Patch: s.BindFace("side")})
		}, nil},
		{"wrong unit", func(s *study.Study) { s.Conditions[0].Value.Unit = "bar" },
			[]string{"condition.unit inlet"}},
		{"unknown kind", func(s *study.Study) { addCondition(s, "odd", s.BindFace("side")); s.Conditions[2].Kind = "fan" },
			[]string{"condition.unit odd"}},
		{"no pressure", func(s *study.Study) {
			s.Conditions[1] = study.Condition{ID: "outlet", Kind: study.ConditionVelocityInlet, Patch: "L0002",
				Value: study.Quantity{Value: -0.1, Unit: "m/s"}}
		}, []string{"pressure.noReference openings"}},
		{"total pressure is a reference", func(s *study.Study) {
			s.Conditions[1].Kind = study.ConditionTotalPressureInlet
		}, nil},
	}
	for _, c := range cases {
		s := pipeStudy()
		c.change(&s)
		if got := summaries(study.Check(s)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func addCondition(s *study.Study, id string, patch study.PatchID) {
	value := study.Quantity{Value: 1, Unit: "m/s"}
	s.Conditions = append(s.Conditions, study.Condition{ID: id, Kind: study.ConditionMovingWall, Patch: patch, Value: value})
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

func TestCheckRegime(t *testing.T) {
	diameter := map[study.PatchID]float64{"L0001": 0.010}
	area := map[study.PatchID]float64{"L0001": math.Pi * 0.010 * 0.010 / 4}
	cases := []struct {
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
	for _, c := range cases {
		s := pipeStudy()
		s.Conditions[0].Kind, s.Conditions[0].Value = c.kind, c.value
		if got := summaries(study.CheckRegime(s, diameter, area)); !slices.Equal(got, c.want) {
			t.Errorf("%s %v: got %v, want %v", c.kind, c.value, got, c.want)
		}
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
