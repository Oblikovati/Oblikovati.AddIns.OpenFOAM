// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// The texts that more than one surface has, or that are long.
const (
	textNoRuntime     = "No OpenFOAM is on this computer. Install it, then open Flow again. You can prepare a study without it."
	textWalls         = "Each face without an inlet or an outlet is a wall."
	textNoPart        = "Open a part to use Flow"
	textNoOpenings    = "The study has no openings yet. The fluid needs one inlet and one outlet."
	textNoStudy       = "This part has no study yet. A study has the fluid, the openings, and the mesh of one body."
	textDraft         = "Correct the marked entry."
	textClickFace     = "Click the face around the opening in the view."
	textClickWallFace = "Click one or more wall faces of the body."
	textGiveValue     = "Give a value."
	textStale         = "The study or the part changed after this run. Solve again."
	textChecking      = "Flow checks if this result is for the part as it is now."
	textUnknown       = "Flow cannot read the part, so it is not known if this result is for the part as it is now."
	textComplete      = "The run came to its end, and its values are stable."
	textStopped       = "The run stopped before its end. Its values are not final."
	textRunning       = "The run uses the study and the part of its start. You can go on with your work."
	textWaiting       = "Flow reads the part, or waits for the end of a different run."
	textClosedRun     = "The run of a closed document goes on. This study starts after its end. You can also stop that run."
	notKnown          = "not known"

	textPressureComes  = "Flow makes the picture of the results."
	textShearOnlyWalls = "Wall shear stress is only on walls. Sections and streamlines are hidden."

	otherFinding = "One entry of this study is not correct."
)

// findingTexts tells the user what to do. The messages of the engine name internal IDs.
var findingTexts = map[string]string{
	study.CodeFluidMissing:        "Select a fluid, or give a density and a viscosity above 0.",
	study.CodeOpeningTooFew:       "Add one more opening. The fluid must enter and leave.",
	study.CodeOpeningNoInlet:      "Add an inlet.",
	study.CodeOpeningNoOutlet:     "Add an outlet.",
	study.CodeConditionMissing:    "This opening has no condition. Remove it, or add an inlet or an outlet here.",
	study.CodeConditionDuplicate:  "This opening has two conditions. Remove it and select it again.",
	study.CodeConditionPatch:      "The opening of a condition is not in the study.",
	study.CodeConditionUnit:       "The unit does not agree with the condition. Select a unit from the list.",
	study.CodeConditionNotAbove0:  "Give a value above 0.",
	study.CodePressureNoReference: "One opening needs a pressure. Make one opening an outlet with a pressure.",
	study.CodeFlowImbalance:       "The flow into the openings does not equal the flow out. Match the flows, or use a pressure on one opening.",
	study.CodeConditionPatchKind:  "This condition is not possible at this place. Select a different one.",
	study.CodeConditionDirection:  "The moving or rotating wall needs a direction or axis.",
	study.CodeDomainUnknown:       "Select where the fluid is.",
	study.CodeInsidePoint:         "The inside point is not in the fluid, or it is too close to a wall. Move it into the fluid, or reset it.",
	study.CodeFaceBothRoles:       "One face is a wall and also an opening. Remove one of the two.",
	study.CodeRegimeTurbulent:     "The flow is not laminar: the Reynolds number is above 2000. Use a smaller flow or a thicker fluid.",
	study.CodeRegimeNoGeometry:    "The size of this opening is not known. Remove the opening and select it again.",
	domain.CodeLoopChanged:        "The holes of the face changed. Remove the opening and select it again.",
	domain.CodeFrontInPart: "The space in front of this opening is within the outer limits of the part, and Flow does not calculate the flow there. " +
		"If the channel goes on there, select the opening at its end.",
	CodeFaceLost:        "The face is not in the part any more. Remove the opening and select it again.",
	CodeBodyLost:        "The body of this study is not in the part any more. Select a body.",
	CodeMeshTooLarge:    "The mesh has too many cells. Use fewer cells across the opening.",
	study.CodeMeshRange: "Check the mesh settings and local mesh sizes.",
}

// rangeTexts are for the fields that have limits. The key is the target of the finding.
var rangeTexts = map[string]string{
	"mesh.cellsAcrossOpening": "Cells across the opening: give 4 to 200.",
	"mesh.surfaceLevel":       "Finer cells at the surface: give 0 to 6.",
	"mesh.layers":             "Layers at the walls: give 0 to 20.",
	"mesh.layerGrowth":        "Growth of the layers: give 1 to 2.",
	"mesh.maxCells":           "Largest number of cells: give 1000 to 100 000 000.",
	"stop.maxIterations":      "Iterations: give 1 or more.",
	"stop.stableWindow":       "Iterations with a stable result: give 1 or more.",
	"stop.residualTarget":     "Target of the residuals: give a number between 0 and 1.",
	"stop.stableTolerance":    "Tolerance of a stable result: give a number between 0 and 1.",
	"stop.velocityRelaxation": "Velocity relaxation: leave blank for automatic, or give a number above 0 to 1.",
}

// stageTexts are the words for the stages of the engine.
var stageTexts = map[string]string{
	"": "Starting", pipeline.StageMesh: "Meshing", pipeline.StageDecompose: "Preparing", pipeline.StageSolve: "Solving",
}

// stageText also takes the word of an outcome, which is the last stage of a run.
func stageText(stage string) string {
	return cmp.Or(stageTexts[stage], outcomeMarks[pipeline.Outcome(stage)].badge, stage)
}

func findingText(f study.Finding) string {
	return cmp.Or(rangeTexts[f.Target], findingTexts[f.Code], otherFinding)
}

// Missing tells the user what a run still needs, with one text for each thing that the badges
// count. The name of the opening or of the field goes before the text when it is about one. It
// is empty for a study that is ready.
//
//	reasons := panels.Missing(view.Studies[0])
func Missing(s StudyView) []string {
	var texts []string
	for _, one := range shortcomings(s) {
		texts = append(texts, one.text)
	}
	return texts
}

// The names of the choices. An edit has the text of a choice, thus no two texts are equal.
type kindName struct {
	kind study.ConditionKind
	name string
}

var flowKinds = []kindName{
	{study.ConditionFlowRateInlet, "Inlet, volume flow"},
	{study.ConditionMassFlowInlet, "Inlet, mass flow"},
	{study.ConditionVelocityInlet, "Inlet, speed"},
	{study.ConditionTotalPressureInlet, "Inlet, total pressure"},
	{study.ConditionPressureOutlet, "Outlet, pressure"},
	{study.ConditionFlowRateOutlet, "Outlet, volume flow"},
	{study.ConditionMassFlowOutlet, "Outlet, mass flow"},
}

func flowKindNames() []string {
	names := make([]string, len(flowKinds))
	for i, k := range flowKinds {
		names[i] = k.name
	}
	return names
}

func kindText(kind study.ConditionKind) string {
	i := slices.IndexFunc(flowKinds, func(k kindName) bool { return k.kind == kind })
	if i < 0 {
		return ""
	}
	return flowKinds[i].name
}

// The two domains, in the order of the choice.
const (
	domainInside = "Inside the part"
	domainBody   = "The body"
)

func domainText(kind study.DomainKind) string {
	if kind == study.DomainFluidBody {
		return domainBody
	}
	return domainInside
}

// bodyNames gives a different name to each body, because the CAD program permits equal ones.
func bodyNames(bodies []BodyChoice) []string {
	var names []string
	for _, b := range bodies {
		name := b.Name
		for i := 2; slices.Contains(names, name); i++ {
			name = b.Name + " (" + strconv.Itoa(i) + ")"
		}
		names = append(names, name)
	}
	return names
}

// numberText has a point and at most digits digits. With -1 it is the shortest text that gives
// the same number.
func numberText(value float64, digits int) string {
	return strconv.FormatFloat(value, 'g', digits, 64)
}

// readable rounds a measured number to 3 digits and never has an exponent below a million.
func readable(value float64) string {
	rounded, err := strconv.ParseFloat(numberText(value, 3), 64)
	if err != nil {
		return notKnown
	}
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

// countText puts a space between thousands: "132 000".
func countText(count int) string {
	digits := strconv.Itoa(count)
	var groups []string
	for len(digits) > 3 {
		groups = append(groups, digits[len(digits)-3:])
		digits = digits[:len(digits)-3]
	}
	groups = append(groups, digits)
	slices.Reverse(groups)
	return strings.Join(groups, " ")
}
