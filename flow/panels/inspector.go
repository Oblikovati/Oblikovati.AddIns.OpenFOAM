// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"fmt"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/fluids"
	"oblikovati.org/flow/flow/studybook"
)

const inspectorWidth = 300 // pixels, from the design system

// EnvironmentID is the workbench in which the host shows the inspector.
const EnvironmentID = "com.oblikovati.flow.workbench"

// Inspector gives the window with the selected study. The button to finish is in its header,
// because the live window draws no ribbon of an add-in (ADR-0014).
//
//	_, err := link.Client().DockableWindows().Set(panels.Inspector(view))
func Inspector(v View) wire.DockableWindowSpec {
	window := wire.DockableWindowSpec{
		ID: InspectorWindow, Title: "Flow", IconSVG: iconFlow, Visible: true, Dock: types.DockRight, HeaderCommandIDs: []string{CommandFinish},
		Placement: &wire.DockPlacementSpec{
			Slot: types.DockRight, PreferredWidth: inspectorWidth, Startup: types.StartupWithEnvironment, EnvironmentID: EnvironmentID,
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
	window.Controls = append(window.Controls, f.state(), f.general(), f.fluid(), f.openings(), f.mesh(), f.solve())
	// Solve has no command yet, so the button only shows its place.
	window.Footer = &wire.PanelFooterSpec{PrimaryLabel: "Solve", PrimaryCommandID: CommandSolve, PrimaryDisabled: true}
	return window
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

// state is the first thing of the window: what is missing, or that the study is ready.
func (f form) state() wire.PanelControlSpec {
	texts := Missing(f.study)
	count := len(f.study.Findings) + len(f.study.Drafts)
	if count == 0 {
		return callout("state", "Ready", "The study has all that a run needs.", types.CalloutSuccess)
	}
	return callout("state", fmt.Sprintf("%d missing", count), strings.Join(texts, "\n"), types.CalloutWarning)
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
	if _, err := Apply(Edit{Control: control, Text: text}, f.study.Entry, f.view.Bodies); err != nil {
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
	return section("study", "Study", []field{
		{"Name", f.typed(client.PanelTextBox("name", "", entry.Study.Name))},
		{"Body", body},
	}, client.PanelLabel("label.domain", "The fluid is"), domains)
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
	return section("mesh", "Mesh", []field{
		{"Cells across the opening", f.number("cells", numberText(float64(mesh.CellsAcrossOpening), -1))},
		{"Layers at the walls", f.number("layers", numberText(float64(mesh.Layers), -1))},
		readout("estimate", "Cells", estimate),
	})
}

func (f form) solve() wire.PanelControlSpec {
	fields := []field{{"Iterations", f.number("iterations", numberText(float64(f.study.Entry.Study.Stop.MaxIterations), -1))}}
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
	if run := f.study.Entry.Run; run != nil {
		fields = append(fields, readout("lastRun", "Last run", lastRunText(*run, f.study.Freshness)))
	}
	return section("solve", "Solve", fields, below...)
}

func lastRunText(run studybook.RunSummary, freshness studybook.Freshness) string {
	text := outcomeMarks[run.Outcome].badge
	if freshness == studybook.Stale {
		text += ", " + stale.badge
	}
	return text
}
