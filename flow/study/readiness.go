// SPDX-License-Identifier: GPL-3.0-or-later

package study

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Finding is one fact that a study still needs. Code is the rule and Target is
// the field, patch, or condition that repairs it.
type Finding struct {
	Code    string `json:"code"`
	Target  string `json:"target"`
	Message string `json:"message"`
}

// The finding codes.
const (
	codeFluidMissing        = "fluid.missing"
	codeOpeningTooFew       = "opening.tooFew"
	codeConditionMissing    = "condition.missing"
	codeConditionDuplicate  = "condition.duplicate"
	codeConditionPatch      = "condition.unknownPatch"
	codeConditionUnit       = "condition.unit"
	codePressureNoReference = "pressure.noReference"
	codeMeshRange           = "mesh.range"
	codeRegimeTurbulent     = "regime.turbulent"
)

// maxLaminarReynolds is the usual transition limit of flow in a duct.
const maxLaminarReynolds = 2000

// conditionDimensions gives the dimension of the value of each kind.
var conditionDimensions = map[ConditionKind]Dimension{
	ConditionFlowRateInlet:      VolumeFlow,
	ConditionVelocityInlet:      Velocity,
	ConditionTotalPressureInlet: Pressure,
	ConditionPressureOutlet:     Pressure,
	ConditionMovingWall:         Velocity,
}

// Check returns the findings that need no geometry, sorted by code and target.
//
//	for _, f := range study.Check(s) { log.Info(f.Message, "code", f.Code) }
func Check(s Study) []Finding {
	return sortFindings(slices.Concat(
		checkFluid(s.Fluid),
		checkOpenings(s),
		checkConditions(s),
		checkPressureReference(s),
		checkMesh(s.Mesh),
	))
}

func sortFindings(findings []Finding) []Finding {
	slices.SortStableFunc(findings, func(a, b Finding) int {
		return cmp.Or(strings.Compare(a.Code, b.Code), strings.Compare(a.Target, b.Target))
	})
	return findings
}

func checkFluid(f Fluid) []Finding {
	if isPositive(f.DensityKgM3) && isPositive(f.KinematicViscosityM2S) {
		return nil
	}
	message := fmt.Sprintf("fluid %q has density %v kg/m3 and viscosity %v m2/s: expected both above 0",
		f.Name, f.DensityKgM3, f.KinematicViscosityM2S)
	return []Finding{{codeFluidMissing, "fluid", message}}
}

func isPositive(v float64) bool {
	return isFinite(v) && v > 0
}

func checkOpenings(s Study) []Finding {
	var findings []Finding
	if len(s.Openings) < 2 {
		message := fmt.Sprintf("the study has %d openings: expected 2 or more", len(s.Openings))
		findings = append(findings, Finding{codeOpeningTooFew, "openings", message})
	}
	for _, o := range s.Openings {
		if !slices.ContainsFunc(s.Conditions, func(c Condition) bool { return c.Patch == o.Patch && isFlow(c.Kind) }) {
			message := fmt.Sprintf("opening %s has no condition: expected an inlet or an outlet", o.Patch)
			findings = append(findings, Finding{codeConditionMissing, string(o.Patch), message})
		}
	}
	return findings
}

// isFlow tells if fluid can pass through a patch with this condition.
func isFlow(kind ConditionKind) bool {
	return kind == ConditionFlowRateInlet || kind == ConditionVelocityInlet || isPressure(kind)
}

func isPressure(kind ConditionKind) bool {
	return kind == ConditionTotalPressureInlet || kind == ConditionPressureOutlet
}

func checkConditions(s Study) []Finding {
	var findings []Finding
	patches, ids := map[PatchID]int{}, map[string]int{}
	for _, c := range s.Conditions {
		patches[c.Patch]++
		ids[c.ID]++
		// Report a repeat one time, at its second use.
		if patches[c.Patch] == 2 {
			findings = append(findings, duplicate("patch", string(c.Patch)))
		}
		if ids[c.ID] == 2 {
			findings = append(findings, duplicate("condition ID", c.ID))
		}
		findings = append(findings, checkPatch(s, c)...)
		findings = append(findings, checkValue(c)...)
	}
	return findings
}

func duplicate(what, name string) Finding {
	message := fmt.Sprintf("%s %q is used by more than one condition: expected one", what, name)
	return Finding{codeConditionDuplicate, name, message}
}

func checkPatch(s Study, c Condition) []Finding {
	isOpening := slices.ContainsFunc(s.Openings, func(o Opening) bool { return o.Patch == c.Patch })
	isFace := slices.ContainsFunc(s.Faces, func(b PatchBinding) bool { return b.Patch == c.Patch })
	if isOpening || isFace {
		return nil
	}
	message := fmt.Sprintf("condition %q is on patch %q: expected the ID of a face or an opening", c.ID, c.Patch)
	return []Finding{{codeConditionPatch, c.ID, message}}
}

// checkValue finds a value that does not fit the kind. A slip wall has no value.
func checkValue(c Condition) []Finding {
	if c.Kind == ConditionSlipWall {
		return nil
	}
	dimension, ok := conditionDimensions[c.Kind]
	if !ok {
		message := fmt.Sprintf("condition %q has kind %q: expected a known condition kind", c.ID, c.Kind)
		return []Finding{{codeConditionUnit, c.ID, message}}
	}
	if _, err := c.Value.In(dimension); err != nil {
		return []Finding{{codeConditionUnit, c.ID, fmt.Sprintf("condition %q: %v", c.ID, err)}}
	}
	return nil
}

func checkPressureReference(s Study) []Finding {
	for _, c := range s.Conditions {
		onOpening := slices.ContainsFunc(s.Openings, func(o Opening) bool { return o.Patch == c.Patch })
		if onOpening && isPressure(c.Kind) {
			return nil
		}
	}
	message := "no opening has a pressure condition: expected a pressure outlet or a total pressure inlet"
	return []Finding{{codePressureNoReference, "openings", message}}
}

type meshLimit struct {
	field            string
	value, low, high float64
}

func checkMesh(m MeshRequest) []Finding {
	var findings []Finding
	for _, l := range []meshLimit{
		{"cellsAcrossOpening", float64(m.CellsAcrossOpening), 4, 200},
		{"surfaceLevel", float64(m.SurfaceLevel), 0, 6},
		{"layers", float64(m.Layers), 0, 20},
		{"layerGrowth", m.LayerGrowth, 1, 2},
		{"maxCells", float64(m.MaxCells), 1000, 1e8},
	} {
		// The negated form also refuses NaN.
		if !(l.value >= l.low && l.value <= l.high) {
			message := fmt.Sprintf("mesh %s is %v: expected %v to %v", l.field, l.value, l.low, l.high)
			findings = append(findings, Finding{codeMeshRange, "mesh." + l.field, message})
		}
	}
	return findings
}

// CheckRegime finds inlets whose flow is not laminar. It needs the geometry of
// each inlet patch, and it skips a patch without it. Check reports a wrong
// fluid or value.
//
//	found := study.CheckRegime(s, map[study.PatchID]float64{"L0001": 0.01}, areas)
func CheckRegime(s Study, hydraulicDiameterM map[PatchID]float64, areaM2 map[PatchID]float64) []Finding {
	var findings []Finding
	for _, c := range s.Conditions {
		speed, ok := inletSpeed(c, areaM2[c.Patch])
		reynolds := speed * hydraulicDiameterM[c.Patch] / s.Fluid.KinematicViscosityM2S
		if !ok || !isFinite(reynolds) || reynolds <= maxLaminarReynolds {
			continue
		}
		message := fmt.Sprintf("condition %q gives Reynolds number %.0f: expected %d or less for laminar flow",
			c.ID, reynolds, maxLaminarReynolds)
		findings = append(findings, Finding{codeRegimeTurbulent, c.ID, message})
	}
	return sortFindings(findings)
}

// inletSpeed returns the mean speed in m/s of a velocity or flow-rate inlet.
func inletSpeed(c Condition, areaM2 float64) (float64, bool) {
	switch c.Kind {
	case ConditionVelocityInlet:
		speed, err := c.Value.In(Velocity)
		return math.Abs(speed), err == nil
	case ConditionFlowRateInlet:
		flow, err := c.Value.In(VolumeFlow)
		return math.Abs(flow) / areaM2, err == nil && areaM2 > 0
	}
	return 0, false
}
