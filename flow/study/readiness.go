// SPDX-License-Identifier: GPL-3.0-or-later

package study

import (
	"cmp"
	"fmt"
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

// CodeMeshRange is the finding code for each field of the mesh request that is not
// in its range. A package that uses only the mesh request looks for this code.
//
//	refused := finding.Code == study.CodeMeshRange
const CodeMeshRange = "mesh.range"

// The other finding codes. The user interface has a text for each of them.
const (
	CodeFluidMissing        = "fluid.missing"
	CodeOpeningTooFew       = "opening.tooFew"
	CodeOpeningNoInlet      = "opening.noInlet"
	CodeOpeningNoOutlet     = "opening.noOutlet"
	CodeConditionMissing    = "condition.missing"
	CodeConditionDuplicate  = "condition.duplicate"
	CodeConditionPatch      = "condition.unknownPatch"
	CodeConditionUnit       = "condition.unit"
	CodeConditionNotAbove0  = "condition.notPositive"
	CodePressureNoReference = "pressure.noReference"
	CodeFlowImbalance       = "flow.imbalance"
	CodeConditionPatchKind  = "condition.wrongPatchKind"
	CodeConditionDirection  = "condition.direction"
	CodeDomainUnknown       = "domain.unknown"
	CodeInsidePoint         = "domain.insidePoint"
	CodeStopRange           = "stop.range"
	CodeFaceBothRoles       = "face.bothRoles"
	CodeRegimeTurbulent     = "regime.turbulent"
	CodeRegimeNoGeometry    = "regime.noGeometry"
)

// maxLaminarReynolds is the usual transition limit of flow in a duct.
const maxLaminarReynolds = 2000

// The known kinds, in the order that messages list them.
var (
	domainKinds    = []DomainKind{DomainInternal, DomainFluidBody}
	conditionKinds = []ConditionKind{
		ConditionFlowRateInlet, ConditionMassFlowInlet, ConditionVelocityInlet, ConditionTotalPressureInlet,
		ConditionPressureOutlet, ConditionFlowRateOutlet, ConditionMassFlowOutlet,
		ConditionSlipWall, ConditionMovingWall, ConditionRotatingWall,
	}
)

// conditionDimensions gives the dimension of the value of each kind.
var conditionDimensions = map[ConditionKind]Dimension{
	ConditionFlowRateInlet:      VolumeFlow,
	ConditionMassFlowInlet:      MassFlow,
	ConditionVelocityInlet:      Velocity,
	ConditionTotalPressureInlet: Pressure,
	ConditionPressureOutlet:     Pressure,
	ConditionFlowRateOutlet:     VolumeFlow,
	ConditionMassFlowOutlet:     MassFlow,
	ConditionMovingWall:         Velocity,
	ConditionRotatingWall:       AngularVelocity,
}

// Check returns the findings that need no geometry, sorted by code and target.
//
//	for _, f := range study.Check(s) { log.Info(f.Message, "code", f.Code) }
func Check(s Study) []Finding {
	return sortFindings(slices.Concat(
		checkDomain(s.Domain),
		checkInsidePoint(s.InsidePointM),
		checkFluid(s.Fluid),
		checkOpenings(s),
		checkFaceRoles(s),
		checkConditions(s),
		checkPressureReference(s),
		checkFlowBalance(s),
		checkMesh(s.Mesh),
		checkLocalSizes(s),
		checkStop(s.Stop),
	))
}

func sortFindings(findings []Finding) []Finding {
	slices.SortStableFunc(findings, func(a, b Finding) int {
		return cmp.Or(strings.Compare(a.Code, b.Code), strings.Compare(a.Target, b.Target))
	})
	return findings
}

func checkDomain(domain DomainKind) []Finding {
	if slices.Contains(domainKinds, domain) {
		return nil
	}
	message := fmt.Sprintf("domain %q is unknown: expected one of %s", domain, joinKinds(domainKinds))
	return []Finding{{CodeDomainUnknown, "domain", message}}
}

func checkInsidePoint(point *[3]float64) []Finding {
	if point == nil || allFinite(*point) {
		return nil
	}
	message := fmt.Sprintf("inside point %v is not finite: expected 3 finite coordinates in metres", *point)
	return []Finding{{CodeInsidePoint, "domain.insidePoint", message}}
}

func joinKinds[K ~string](kinds []K) string {
	names := make([]string, len(kinds))
	for i, k := range kinds {
		names[i] = string(k)
	}
	return strings.Join(names, ", ")
}

func (s Study) hasOpening(patch PatchID) bool {
	return slices.ContainsFunc(s.Openings, func(o Opening) bool { return o.Patch == patch })
}

func (s Study) hasFace(patch PatchID) bool {
	return slices.ContainsFunc(s.Faces, func(b PatchBinding) bool { return b.Patch == patch })
}

// checkFaceRoles finds a face that is a wall and, as a whole, also an opening.
func checkFaceRoles(s Study) []Finding {
	var findings []Finding
	for _, b := range s.Faces {
		i := slices.IndexFunc(s.Openings, func(o Opening) bool { return o.FaceKey == b.FaceKey && s.IsWholeFace(o) })
		if i >= 0 {
			message := fmt.Sprintf("face %q is patch %s and also opening %s: expected one of the two",
				b.FaceKey, b.Patch, s.Openings[i].Patch)
			findings = append(findings, Finding{CodeFaceBothRoles, string(b.Patch), message})
		}
	}
	return findings
}

func checkFluid(f Fluid) []Finding {
	if isPositive(f.DensityKgM3) && isPositive(f.KinematicViscosityM2S) {
		return nil
	}
	message := fmt.Sprintf("fluid %q has density %v kg/m3 and viscosity %v m2/s: expected both above 0",
		f.Name, f.DensityKgM3, f.KinematicViscosityM2S)
	return []Finding{{CodeFluidMissing, "fluid", message}}
}

func isPositive(v float64) bool {
	return isFinite(v) && v > 0
}

func checkOpenings(s Study) []Finding {
	findings := checkOpeningCount(s)
	for _, o := range s.Openings {
		if !s.hasFlow(o.Patch) {
			message := fmt.Sprintf("opening %s has no condition: expected an inlet or an outlet", o.Patch)
			findings = append(findings, Finding{CodeConditionMissing, string(o.Patch), message})
		}
	}
	return findings
}

// checkOpeningCount names only what is missing, so that the number of the findings is the
// number of the openings that the user must still add. Two openings can be two inlets with
// different total pressures, so it does not judge a study with two or more.
func checkOpeningCount(s Study) []Finding {
	if len(s.Openings) >= 2 {
		return nil
	}
	if len(s.Openings) == 1 && !s.hasFlow(s.Openings[0].Patch) {
		return []Finding{{CodeOpeningTooFew, "openings", "the study has 1 opening: expected 2 or more"}}
	}
	hasInlet := slices.ContainsFunc(s.Conditions, func(c Condition) bool { return s.hasOpening(c.Patch) && c.Kind.IsInlet() })
	hasOutlet := slices.ContainsFunc(s.Conditions, func(c Condition) bool { return s.hasOpening(c.Patch) && c.Kind.IsOutlet() })
	var findings []Finding
	if !hasInlet {
		findings = append(findings, Finding{CodeOpeningNoInlet, "openings", "no opening is an inlet: expected one where fluid enters"})
	}
	if !hasOutlet {
		findings = append(findings, Finding{CodeOpeningNoOutlet, "openings", "no opening is an outlet: expected one where fluid leaves"})
	}
	return findings
}

// hasFlow tells if an opening has a condition for fluid that enters or leaves.
func (s Study) hasFlow(patch PatchID) bool {
	return slices.ContainsFunc(s.Conditions, func(c Condition) bool { return c.Patch == patch && c.Kind.IsFlow() })
}

func checkConditions(s Study) []Finding {
	findings := checkRepeats(s.Conditions)
	for _, c := range s.Conditions {
		findings = append(findings, checkPatch(s, c)...)
		findings = append(findings, checkValue(c)...)
		findings = append(findings, checkDirection(c)...)
	}
	return findings
}

// checkRepeats reports a repeated patch or ID one time, at its second use.
func checkRepeats(conditions []Condition) []Finding {
	var findings []Finding
	patches, ids := map[PatchID]int{}, map[string]int{}
	for _, c := range conditions {
		patches[c.Patch]++
		ids[c.ID]++
		if patches[c.Patch] == 2 {
			findings = append(findings, duplicate("patch", string(c.Patch)))
		}
		if ids[c.ID] == 2 {
			findings = append(findings, duplicate("condition ID", c.ID))
		}
	}
	return findings
}

func duplicate(what, name string) Finding {
	message := fmt.Sprintf("%s %q is used by more than one condition: expected one", what, name)
	return Finding{CodeConditionDuplicate, name, message}
}

// checkPatch finds a condition on no patch, or on a patch of the wrong sort:
// flow kinds need an opening and wall kinds need a face.
func checkPatch(s Study, c Condition) []Finding {
	isOpening, isFace := s.hasOpening(c.Patch), s.hasFace(c.Patch)
	if !isOpening && !isFace {
		message := fmt.Sprintf("condition %q is on patch %q: expected the ID of a face or an opening", c.ID, c.Patch)
		return []Finding{{CodeConditionPatch, c.ID, message}}
	}
	expected := ""
	if c.Kind.IsFlow() && !isOpening {
		expected = "an opening patch"
	}
	if c.Kind.IsWall() && !isFace {
		expected = "a face patch"
	}
	if expected == "" {
		return nil
	}
	message := fmt.Sprintf("condition %q of kind %s is on patch %s: expected %s", c.ID, c.Kind, c.Patch, expected)
	return []Finding{{CodeConditionPatchKind, c.ID, message}}
}

// checkValue finds a value that does not fit the kind. A flow-rate or velocity opening with
// a value of 0 or less is a wall or reversed, and its entries would be wrong. A pressure can
// be below 0, because it is relative. A moving wall with a speed below 0 moves against its
// direction, and with 0 it is a wall without slip.
func checkValue(c Condition) []Finding {
	si, err := c.SI()
	if err != nil {
		return []Finding{{CodeConditionUnit, c.ID, err.Error()}}
	}
	if si > 0 || !givesSpeed(c.Kind) {
		return nil
	}
	direction := "enters"
	if c.Kind.IsOutlet() {
		direction = "leaves"
	}
	message := fmt.Sprintf("condition %q of kind %s has the value %v %s: expected a value above 0 for fluid that %s",
		c.ID, c.Kind, c.Value.Value, c.Value.Unit, direction)
	return []Finding{{CodeConditionNotAbove0, c.ID, message}}
}

// SI returns the value of a condition in the SI unit that its kind needs. A slip
// wall has no value and gives 0.
//
//	flow, err := condition.SI() // m3/s for a flow-rate inlet
func (c Condition) SI() (float64, error) {
	if c.Kind == ConditionSlipWall {
		return 0, nil
	}
	dimension, ok := conditionDimensions[c.Kind]
	if !ok {
		return 0, fmt.Errorf("condition %q has kind %q: expected one of %s", c.ID, c.Kind, joinKinds(conditionKinds))
	}
	si, err := c.Value.In(dimension)
	if err != nil {
		return 0, fmt.Errorf("condition %q: %w", c.ID, err)
	}
	return si, nil
}

// checkDirection refuses non-finite components, a moving wall without direction,
// and a rotating wall without finite origin and non-zero axis direction.
func checkDirection(c Condition) []Finding {
	finiteDir, finiteOrigin := allFinite(c.Direction), allFinite(c.Origin)
	needsAxis := c.Kind == ConditionMovingWall || c.Kind == ConditionRotatingWall
	if finiteDir && finiteOrigin && !(needsAxis && c.Direction == [3]float64{}) {
		return nil
	}
	if c.Kind == ConditionRotatingWall {
		message := fmt.Sprintf("condition %q has origin %v and direction %v: expected finite numbers and a non-zero axis direction for a rotating wall",
			c.ID, c.Origin, c.Direction)
		return []Finding{{CodeConditionDirection, c.ID, message}}
	}
	message := fmt.Sprintf("condition %q has direction %v: expected finite numbers, not all 0 for a moving wall",
		c.ID, c.Direction)
	return []Finding{{CodeConditionDirection, c.ID, message}}
}

func allFinite(v [3]float64) bool {
	return !slices.ContainsFunc(v[:], func(x float64) bool { return !isFinite(x) })
}

// checkPressureReference waits until each opening has its condition. A missing opening or
// condition has its own finding, and its repair can bring the pressure.
func checkPressureReference(s Study) []Finding {
	isUnset := func(o Opening) bool { return !s.hasFlow(o.Patch) }
	if len(s.Openings) < 2 || slices.ContainsFunc(s.Openings, isUnset) {
		return nil
	}
	for _, c := range s.Conditions {
		if s.hasOpening(c.Patch) && c.Kind.IsPressure() {
			return nil
		}
	}
	message := "no opening has a pressure condition: expected a pressure outlet or a total pressure inlet"
	return []Finding{{CodePressureNoReference, "openings", message}}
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
			findings = append(findings, Finding{CodeMeshRange, "mesh." + l.field, message})
		}
	}
	return findings
}

func checkLocalSizes(s Study) []Finding {
	var findings []Finding
	seen, minLevel := map[string]int{}, max(1, s.Mesh.SurfaceLevel)
	for i, ls := range s.Mesh.LocalSizes {
		target := localSizeTarget(ls.ID, i)
		findings = append(findings, checkLocalSizeID(ls.ID, target, seen)...)
		findings = append(findings, checkLocalSizePatches(s, ls, target)...)
		findings = append(findings, checkLocalSizeLevel(ls, minLevel, target)...)
	}
	return findings
}

func localSizeTarget(id string, index int) string {
	if strings.TrimSpace(id) == "" {
		return fmt.Sprintf("mesh.local.%d", index)
	}
	return "mesh.local." + id
}

func checkLocalSizeID(id, target string, seen map[string]int) []Finding {
	if strings.TrimSpace(id) == "" {
		return []Finding{{CodeMeshRange, target, "local mesh size has an empty ID: expected a non-empty unique ID"}}
	}
	seen[id]++
	if seen[id] == 2 {
		return []Finding{{CodeMeshRange, target, fmt.Sprintf("local mesh size ID %q is used more than once: expected unique IDs", id)}}
	}
	return nil
}

func checkLocalSizePatches(s Study, ls LocalMeshSize, target string) []Finding {
	if len(ls.Patches) == 0 {
		return []Finding{{CodeMeshRange, target, fmt.Sprintf("local mesh size %q has no patches: expected one or more faces or openings", ls.ID)}}
	}
	var findings []Finding
	for _, p := range ls.Patches {
		if !s.hasFace(p) && !s.hasOpening(p) {
			msg := fmt.Sprintf("local mesh size %q names unknown patch %q: expected a face or opening of the study", ls.ID, p)
			findings = append(findings, Finding{CodeMeshRange, target, msg})
		}
	}
	return findings
}

func checkLocalSizeLevel(ls LocalMeshSize, minLevel int, target string) []Finding {
	if ls.Level >= minLevel && ls.Level <= 6 {
		return nil
	}
	msg := fmt.Sprintf("local mesh size %q has level %d: expected %d to 6", ls.ID, ls.Level, minLevel)
	return []Finding{{CodeMeshRange, target, msg}}
}

func checkStop(r StopRules) []Finding {
	var findings []Finding
	if r.MaxIterations < 1 {
		findings = append(findings, stopFinding("maxIterations", float64(r.MaxIterations), "1 or more"))
	}
	if r.StableWindow < 1 {
		findings = append(findings, stopFinding("stableWindow", float64(r.StableWindow), "1 or more"))
	}
	if !isFraction(r.ResidualTarget) {
		findings = append(findings, stopFinding("residualTarget", r.ResidualTarget, "above 0 and below 1"))
	}
	if !isFraction(r.StableTolerance) {
		findings = append(findings, stopFinding("stableTolerance", r.StableTolerance, "above 0 and below 1"))
	}
	if r.VelocityRelaxation != 0 && !(r.VelocityRelaxation > 0 && r.VelocityRelaxation <= 1) {
		findings = append(findings, stopFinding("velocityRelaxation", r.VelocityRelaxation, "0 for automatic or above 0 to 1"))
	}
	return findings
}

func stopFinding(field string, value float64, expected string) Finding {
	return Finding{CodeStopRange, "stop." + field, fmt.Sprintf("stop %s is %v: expected %s", field, value, expected)}
}

// isFraction is false for NaN and infinity too.
func isFraction(v float64) bool { return v > 0 && v < 1 }

// CheckRegime finds inlets whose flow is not laminar, and inlets that it cannot
// judge. A velocity inlet needs a hydraulic diameter, and a flow-rate inlet
// needs a diameter and an area. Check reports a wrong fluid or value.
//
//	found := study.CheckRegime(s, map[study.PatchID]float64{"L0001": 0.01}, areas)
func CheckRegime(s Study, hydraulicDiameterM map[PatchID]float64, areaM2 map[PatchID]float64) []Finding {
	var findings []Finding
	for _, c := range s.Conditions {
		if !givesSpeed(c.Kind) {
			continue
		}
		diameter, area := hydraulicDiameterM[c.Patch], areaM2[c.Patch]
		if !isPositive(diameter) || (needsArea(c.Kind) && !isPositive(area)) {
			findings = append(findings, noGeometry(c, diameter, area))
			continue
		}
		findings = append(findings, checkReynolds(c, diameter, area, s.Fluid)...)
	}
	return sortFindings(findings)
}

func noGeometry(c Condition, diameterM, areaM2 float64) Finding {
	message := fmt.Sprintf("condition %q on patch %s has diameter %v m and area %v m2: expected both above 0",
		c.ID, c.Patch, diameterM, areaM2)
	return Finding{CodeRegimeNoGeometry, string(c.Patch), message}
}

// Reynolds is the Reynolds number of a flow with a mean speed through a hydraulic
// diameter. It is not finite when the viscosity is 0.
//
//	re := study.Reynolds(0.002, 0.010, 1e-6) // 20
func Reynolds(speedMS, hydraulicDiameterM, kinematicViscosityM2S float64) float64 {
	return speedMS * hydraulicDiameterM / kinematicViscosityM2S
}

// OpeningReynolds is the Reynolds number of the inlet on an opening. It is false when
// no velocity or flow-rate inlet on the patch gives a speed, or when the diameter, the
// area for a flow rate, or the viscosity does not permit a number.
//
//	re, ok := s.OpeningReynolds("L0001", 0.010, 7.85e-5)
func (s Study) OpeningReynolds(patch PatchID, hydraulicDiameterM, areaM2 float64) (float64, bool) {
	i := slices.IndexFunc(s.Conditions, func(c Condition) bool { return c.Patch == patch && givesSpeed(c.Kind) })
	if i < 0 || !isPositive(hydraulicDiameterM) {
		return 0, false
	}
	return conditionReynolds(s.Conditions[i], hydraulicDiameterM, areaM2, s.Fluid)
}

// conditionReynolds is false, with the number 0, when the values give no finite number.
func conditionReynolds(c Condition, diameterM, areaM2 float64, fluid Fluid) (float64, bool) {
	speed, ok := openingSpeed(c, areaM2, fluid.DensityKgM3)
	reynolds := Reynolds(speed, diameterM, fluid.KinematicViscosityM2S)
	if !ok || !isPositive(fluid.KinematicViscosityM2S) || !isFinite(reynolds) {
		return 0, false
	}
	return reynolds, true
}

func checkReynolds(c Condition, diameterM, areaM2 float64, fluid Fluid) []Finding {
	reynolds, ok := conditionReynolds(c, diameterM, areaM2, fluid)
	if !ok || reynolds <= maxLaminarReynolds {
		return nil
	}
	message := fmt.Sprintf("condition %q gives Reynolds number %.0f: expected %d or less for laminar flow",
		c.ID, reynolds, maxLaminarReynolds)
	return []Finding{{CodeRegimeTurbulent, c.ID, message}}
}
