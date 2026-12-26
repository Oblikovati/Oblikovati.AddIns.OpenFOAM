// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/fluids"
	"oblikovati.org/flow/flow/studybook"
)

// InspectorWidth is the width of the inspector in pixels, from the design system.
const InspectorWidth = 300

// EnvironmentID is the workbench in which the host shows the inspector.
const EnvironmentID = "com.oblikovati.flow.workbench"

// Inspector gives the window with the selected study. The buttons to finish, to solve, and to
// stop are in its header, because the live window draws no ribbon of an add-in (ADR-0014). It
// draws a footer below all controls, where the user must scroll to it.
//
//	_, err := link.Client().DockableWindows().Set(panels.Inspector(view))
func Inspector(v View) wire.DockableWindowSpec {
	window := wire.DockableWindowSpec{
		ID: InspectorWindow, Title: "Flow", IconSVG: iconFlow, Visible: true, Dock: types.DockRight, HeaderCommandIDs: v.headerCommands(),
		Placement: &wire.DockPlacementSpec{
			Slot: types.DockRight, PreferredWidth: InspectorWidth, Startup: types.StartupWithEnvironment, EnvironmentID: EnvironmentID,
		},
	}
	if v.ReadOnly != "" {
		window.Controls = append(window.Controls, callout("readOnly", "Read only", v.ReadOnly, types.CalloutWarning))
	}
	s, found := v.selected()
	if !found {
		window.Controls = append(window.Controls, noStudy(v)...)
		return window
	}
	f := form{view: v, study: s}
	window.Controls = append(window.Controls, f.state()...)
	window.Controls = append(window.Controls, f.results()...)
	window.Controls = append(window.Controls, f.general(), f.fluid(), f.openings(), f.walls(), f.mesh(), f.solve())
	return window
}

// headerCommands has Solve or Stop, because a study that runs or waits cannot start again. Solve
// is also there for a study with a gap: it then leads the user to the gap.
func (v View) headerCommands() []string {
	commands := []string{CommandFinish}
	if v.Run.StudyID == v.Selected && v.Selected != "" || v.Run.isWaiting(v.Selected) {
		return append(commands, CommandStop)
	}
	if _, found := v.selected(); found && v.ReadOnly == "" {
		commands = append(commands, CommandSolve)
	}
	return commands
}

func noStudy(v View) []wire.PanelControlSpec {
	if v.Document == "" {
		return []wire.PanelControlSpec{client.PanelLabel("empty", textNoPart+".")}
	}
	button := client.PanelButton("newStudy", "New study", CommandNewStudy)
	if v.ReadOnly != "" {
		button.Enabled = new(false)
	}
	return []wire.PanelControlSpec{client.PanelLabel("empty", textNoStudy), button}
}

func callout(id, title, text string, severity types.CalloutSeverity) wire.PanelControlSpec {
	return wire.PanelControlSpec{Kind: types.PanelCallout, ID: id, Title: title, Text: text, CalloutSeverity: severity}
}

// form makes the controls of one study.
type form struct {
	view  View
	study StudyView
}

// results has the last run, and a result that Flow found on this computer. The result of a run
// that goes on replaces both, so Flow offers nothing then.
func (f form) results() []wire.PanelControlSpec {
	controls := Results(f.study.Entry, f.study.Freshness)
	if len(controls) != 0 {
		controls = slices.Insert(controls, 1, f.resultActions()...) // below the outcome, where nobody must scroll
		controls = insertValueDefinition(controls, f.study.Entry, f.view.SelectedValue)
	}
	if found := f.study.Found; found != nil {
		controls = append(controls,
			callout("found", "A result is on this computer", "Outcome: "+OutcomeText(found.Outcome)+". It is for this study and this part.", types.CalloutInfo),
			client.PanelButton("useFound", "Use the result", CommandUseFound))
	}
	controls = append(controls, selectedViewControls(f)...)
	if len(controls) == 0 {
		return nil
	}
	return []wire.PanelControlSpec{section("results", "Results", nil, controls...)}
}

func (f form) resultActions() []wire.PanelControlSpec {
	var actions []wire.PanelControlSpec
	if f.canContinue() {
		actions = append(actions, client.PanelButton("continue", "Continue", CommandContinue))
	}
	return append(actions, f.pressure()...)
}

func (f form) canContinue() bool {
	if !f.study.CanContinue || f.view.ReadOnly != "" {
		return false
	}
	busy := (f.view.Run.StudyID == f.view.Selected && f.view.Selected != "") || f.view.Run.isWaiting(f.view.Selected)
	return !busy
}

func insertValueDefinition(controls []wire.PanelControlSpec, entry studybook.Entry, selectedKey string) []wire.PanelControlSpec {
	def, ok := valueDefinitionControl(entry, selectedKey)
	if !ok {
		return controls
	}
	i := slices.IndexFunc(controls, func(c wire.PanelControlSpec) bool { return c.ID == ControlValues })
	if i < 0 {
		return controls
	}
	controls[i].Value = selectedKey
	return slices.Insert(controls, i+1, def)
}

// pressure has the display button and view controls for the last run.
func (f form) pressure() []wire.PanelControlSpec {
	if !f.study.Entry.Run.Outcome.CanSample() {
		return nil
	}
	hide := client.PanelButton("hidePressure", "Hide results", CommandHide)
	var controls []wire.PanelControlSpec
	switch f.view.Pressure {
	case PressureShown:
		controls = []wire.PanelControlSpec{hide}
	case PressureComes:
		controls = []wire.PanelControlSpec{client.PanelLabel("pressureComes", textPressureComes), hide}
	default:
		controls = []wire.PanelControlSpec{client.PanelButton("showPressure", "Show results", CommandShow)}
	}
	return append(controls, viewControls(f)...)
}

// state is the first thing of the window: the run that goes on, what is missing, or that the
// study is ready.
func (f form) state() []wire.PanelControlSpec {
	if run := f.view.Run; run.StudyID == f.view.Selected {
		return []wire.PanelControlSpec{callout("state", stageText(run.Stage), textRunning, types.CalloutInfo)}
	}
	if f.view.Run.isWaiting(f.view.Selected) {
		return f.waitingState()
	}
	texts := Missing(f.study)
	if len(texts) == 0 {
		return []wire.PanelControlSpec{callout("state", "Ready", "The study has all that a run needs.", types.CalloutSuccess)}
	}
	return []wire.PanelControlSpec{callout("state", missing(len(texts)).badge, strings.Join(texts, "\n"), types.CalloutWarning)}
}

// waitingState has a button for the run of a closed document, because no other surface shows
// that run. The text names nothing of the other study.
func (f form) waitingState() []wire.PanelControlSpec {
	if !f.view.Run.ClosedRun {
		return []wire.PanelControlSpec{callout("state", waiting.badge, textWaiting, types.CalloutInfo)}
	}
	return []wire.PanelControlSpec{
		callout("state", waiting.badge, textClosedRun, types.CalloutInfo),
		client.PanelButton("stopOther", "Stop the other run", CommandStopOther),
	}
}

// field is one row of a section: the label and its control.
type field struct {
	label   string
	control wire.PanelControlSpec
}

// section is a group with a title that the user can close. The labels have 40 % of the width.
func section(id, title string, fields []field, below ...wire.PanelControlSpec) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind: types.PanelAccordion, ID: "section." + id, Title: title, Children: append(grid(id, fields), below...),
	}
}

func grid(id string, fields []field) []wire.PanelControlSpec {
	if len(fields) == 0 {
		return nil
	}
	rows := wire.PanelControlSpec{
		Kind: types.PanelGrid, ID: "grid." + id, ColumnGap: 6, RowGap: 4,
		Columns: []types.GridTrack{{Kind: types.GridTrackFraction, Value: 2}, {Kind: types.GridTrackFraction, Value: 3}},
	}
	for _, one := range fields {
		rows.Children = append(rows.Children, client.PanelLabel("label."+one.control.ID, one.label), one.control)
	}
	return []wire.PanelControlSpec{rows}
}

// typed is a control with a text of the user. The text stays as the user wrote it, because a
// text in a different form would overwrite the field while the user types.
func (f form) typed(control wire.PanelControlSpec) wire.PanelControlSpec {
	id := control.ID
	if text, valid := f.study.Typed[id]; valid {
		control.Value = text
	}
	if text, isDraft := f.study.Drafts[id]; isDraft {
		control.Value = text
		control.ValidationText = f.problem(id, text)
	}
	return f.locked(control)
}

func (f form) problem(control, text string) string {
	edit := Edit{Control: control, Text: text, Openings: f.study.Openings, FaceAxes: f.study.FaceAxes, InsidePointM: f.study.InsidePointM}
	if _, err := Apply(edit, f.study.Entry, f.view.Bodies); err != nil {
		return err.Error()
	}
	return textDraft
}

func (f form) locked(control wire.PanelControlSpec) wire.PanelControlSpec {
	if f.view.ReadOnly != "" {
		control.Enabled = new(false)
	}
	return control
}

func (f form) number(id, stored string) wire.PanelControlSpec {
	return f.typed(client.PanelValueEditor(id, "", stored))
}

func (f form) choice(id string, options []string, selected string) wire.PanelControlSpec {
	return f.locked(client.PanelDropdown(id, "", options, selected))
}

// readout is a row that the user cannot change. The readout control of the host puts its value
// too far to the right in a section, so the window cuts the value. A label has no such defect.
func readout(id, name, value string) field { return field{name, client.PanelLabel(id, value)} }

func (f form) general() wire.PanelControlSpec {
	entry := f.study.Entry
	domains := f.locked(wire.PanelControlSpec{
		Kind: types.PanelSegmented, ID: "domain", Options: []string{domainInside, domainBody}, Value: domainText(entry.Study.Domain),
	})
	body := f.choice("body", bodyNames(f.view.Bodies), f.bodyName())
	body.Placeholder = "Select a body"
	below := append([]wire.PanelControlSpec{client.PanelLabel("label.domain", "The fluid is"), domains}, f.domainPreviewControls()...)
	return section("study", "Study", []field{
		{"Name", f.typed(client.PanelTextBox("name", "", entry.Study.Name))},
		{"Body", body},
	}, below...)
}

func (f form) domainPreviewControls() []wire.PanelControlSpec {
	previewBtn := client.PanelButton("previewDomain", "Preview domain", CommandPreviewDomain)
	if f.view.Preview {
		previewBtn = client.PanelButton("hidePreview", "Hide preview", CommandHidePreview)
	}
	controls := []wire.PanelControlSpec{previewBtn}
	if !f.view.Preview && f.study.Entry.Study.InsidePointM == nil {
		return controls
	}
	fields := []field{
		{"Inside X, mm", f.insideAxis(ControlInsideX, 0)},
		{"Inside Y, mm", f.insideAxis(ControlInsideY, 1)},
		{"Inside Z, mm", f.insideAxis(ControlInsideZ, 2)},
	}
	controls = append(controls, grid("insidePoint", fields)...)
	if f.study.Entry.Study.InsidePointM != nil {
		controls = append(controls, f.locked(client.PanelButton("resetInsidePoint", "Reset inside point", CommandResetInsidePoint)))
	}
	return controls
}

func (f form) insideAxis(id string, axis int) wire.PanelControlSpec {
	stored := ""
	point := f.study.Entry.Study.InsidePointM
	if point == nil {
		point = f.study.InsidePointM
	}
	if point != nil {
		mm := point[axis] * mmPerMetre
		if math.Abs(mm) < 1e-9 {
			mm = 0
		}
		stored = numberText(mm, 6)
	}
	editor := f.number(id, stored)
	editor.Placeholder = "Auto"
	return editor
}

// bodyName is "" for a body that is not in the part any more.
func (f form) bodyName() string {
	names := bodyNames(f.view.Bodies)
	for i, b := range f.view.Bodies {
		if b.Key == f.study.Entry.BodyKey {
			return names[i]
		}
	}
	return ""
}

// fluid has a temperature only for a fluid of the library, whose properties follow from it.
func (f form) fluid() wire.PanelControlSpec {
	entry := f.study.Entry
	names := append(fluids.Names(), ownFluid)
	selected, digits := entry.Fluid.Library, 5
	if selected == "" && entry.Study.Fluid.Name != "" {
		selected, digits = ownFluid, 12
	}
	kind := f.choice("fluid", names, selected)
	kind.Placeholder = "Select a fluid"
	density := f.number("density", numberText(entry.Study.Fluid.DensityKgM3, digits))
	viscosity := f.number("viscosity", numberText(entry.Study.Fluid.KinematicViscosityM2S*squareMMPerSquare, digits))
	fields := []field{{"Fluid", kind}}
	switch selected {
	case "":
		return section("fluid", "Fluid", fields)
	case ownFluid:
	default:
		density.Enabled, viscosity.Enabled = new(false), new(false)
		fields = append(fields, field{"Temperature, °C", f.number("temperature", numberText(entry.Fluid.Celsius, -1))})
	}
	return section("fluid", "Fluid", append(fields, field{"Density, kg/m3", density}, field{"Viscosity, mm2/s", viscosity}))
}

func (f form) mesh() wire.PanelControlSpec {
	mesh := f.study.Entry.Study.Mesh
	estimate := notKnown
	if f.study.EstimatedCells > 0 {
		estimate = "at most " + countText(f.study.EstimatedCells)
	}
	fields := []field{
		{"Cells across the opening", f.number("cells", strconv.Itoa(mesh.CellsAcrossOpening))},
		{"Layers at the walls", f.number("layers", strconv.Itoa(mesh.Layers))},
		{"Layer growth", f.number("layerGrowth", numberText(mesh.LayerGrowth, -1))},
		readout("estimate", "Cells", estimate),
		readout("estimateMemory", "Memory", memoryEstimateText(f.study.EstimatedMemoryBytes)),
	}
	extraFields, runBelow := f.meshRunControls()
	below := append(f.localMeshControls(), runBelow...)
	return section("mesh", "Mesh", append(fields, extraFields...), below...)
}

func (f form) solve() wire.PanelControlSpec {
	fields := []field{
		{"Iterations", f.number("iterations", strconv.Itoa(f.study.Entry.Study.Stop.MaxIterations))},
		{"Velocity relaxation", f.velocityRelaxation()},
	}
	var below []wire.PanelControlSpec
	switch {
	case len(f.view.Runtimes) != 0:
		// The program belongs to the computer, so it can change also for a read-only study.
		programs := client.PanelDropdown(ControlRuntime, "", f.view.Runtimes, f.view.Runtime)
		programs.Tooltip = f.view.Runtime // the field is too narrow for the name of an image
		fields = append(fields, field{"OpenFOAM", programs})
	case f.view.Searching:
		below = append(below, client.PanelLabel("noRuntime", "Flow looks for OpenFOAM on this computer."))
	default:
		below = append(below, client.PanelLabel("noRuntime", cmp.Or(f.view.Problem, textNoRuntime)))
	}
	return section("solve", "Solve", fields, below...)
}

func (f form) velocityRelaxation() wire.PanelControlSpec {
	stored := ""
	if v := f.study.Entry.Study.Stop.VelocityRelaxation; v != 0 {
		stored = numberText(v, -1)
	}
	editor := f.number("velocityRelaxation", stored)
	editor.Placeholder = "Auto"
	return editor
}
