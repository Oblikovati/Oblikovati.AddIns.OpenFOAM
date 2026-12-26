// SPDX-License-Identifier: GPL-3.0-or-later

// Package panels describes what the user sees of Flow: the tree of the studies and the
// inspector. Its functions are pure. They take the state of the session as a View, and they
// call no host.
package panels

import (
	"slices"
	"strings"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// The names of the surfaces in the desktop.
const (
	TreePane        = "flow.tree"
	InspectorWindow = "flow.inspector"
	MonitorWindow   = "flow.monitor"
)

// The commands that a surface starts.
const (
	CommandFinish           = "Flow.Finish"
	CommandNewStudy         = "Flow.NewStudy"
	CommandPreviewDomain    = "Flow.PreviewDomain"
	CommandHidePreview      = "Flow.HidePreview"
	CommandResetInsidePoint = "Flow.ResetInsidePoint"
	CommandAddInlet         = "Flow.AddInlet"
	CommandAddOutlet        = "Flow.AddOutlet"
	CommandAddWallCondition = "Flow.AddWallCondition"
	CommandRemoveCondition  = "Flow.RemoveCondition"
	CommandSolve            = "Flow.Solve"
	CommandContinue         = "Flow.Continue"
	CommandStop             = "Flow.Stop"
	CommandStopOther        = "Flow.StopOther"      // ends the run of RunView.ClosedRun
	CommandQueueUp          = "Flow.QueueUp"        // moves the selected waiting study earlier in the queue
	CommandQueueDown        = "Flow.QueueDown"      // moves the selected waiting study later in the queue
	CommandCancelQueued     = "Flow.CancelQueued"   // removes the selected waiting study from the queue
	CommandShowCause        = "Flow.ShowCause"      // selects what the user must repair after a run
	CommandUseFound         = "Flow.UseFoundResult" // takes the result of StudyView.Found
	CommandShow             = "Flow.ShowPressure"
	CommandHide             = "Flow.HideResult"
	CommandAddSection       = "Flow.AddSection"
	CommandAddStreamlines   = "Flow.AddStreamlines"
	CommandAddStreamPoint   = "Flow.AddStreamPoint"
	CommandAddProbe         = "Flow.AddProbe"
	CommandAddForce         = "Flow.AddForce"
	CommandRemoveView       = "Flow.RemoveView"
	CommandShowMesh         = "Flow.ShowMesh"
	CommandHideMesh         = "Flow.HideMesh"
	CommandAddLocalMesh     = "Flow.AddLocalMesh"
	CommandRemoveLocalMesh  = "Flow.RemoveLocalMesh"
	CommandRunRefusedMesh   = "Flow.RunRefusedMesh"
)

// The items of the menus in the tree.
const (
	MenuNew    = "new"
	MenuFinish = "finish"
	MenuCopy   = "copy"
	MenuDelete = "delete"
	MenuRemove = "remove"
)

// The first part of the control IDs that name a condition, for example "value:C1".
const (
	controlValue = "value:"
	controlUnit  = "unit:"
	controlKind  = "kind:"
	controlAxis  = "axis:"
)

// ControlRuntime is the choice of the OpenFOAM installation. It belongs to this computer and
// not to a study, so Apply does not know it.
const ControlRuntime = "runtime"

// ControlValues is the table of reported values in Results. Selecting a row shows its
// definition below the table and changes no study data.
const ControlValues = "values"

// The controls for the custom inside point in the Study section, in millimetres.
const (
	ControlInsideX = "inside.x"
	ControlInsideY = "inside.y"
	ControlInsideZ = "inside.z"
)

// The codes of the findings that need the geometry of the part. The session makes them.
const (
	CodeFaceLost     = "face.lost"     // the target is a patch or a condition
	CodeBodyLost     = "body.lost"     // the body of the study is not in the part
	CodeMeshTooLarge = "mesh.tooLarge" // the estimate is above the limit of the study
)

// View is all that the surfaces show at one time.
type View struct {
	Document      string // its name, or "" when no part is in front
	ReadOnly      string // the reason, or "" when the studies can change
	Studies       []StudyView
	Selected      string // study ID
	Row           string // the selected row of the tree
	Bodies        []BodyChoice
	Runtimes      []string
	Searching     bool // the search for the runtimes goes on
	Runtime       string
	Problem       string // why there is no runtime, or "" when none is installed
	Run           RunView
	Pressure      PressureState // of the selected study
	Mesh          MeshViewState // of the selected study
	MeshPartial   bool          // true when the shown mesh was trimmed to the edge budget
	Preview       bool          // true when the domain preview is shown for the selected study
	SelectedValue string        // key of the selected row in ControlValues, or ""
}

// PressureState tells if the pressure on the walls is in the view of the desktop.
type PressureState int

// The states of the pressure.
const (
	PressureHidden PressureState = iota
	PressureComes                // a program makes it, and an older one can be in the view
	PressureShown
)

// MeshViewState tells if the mesh edges are in the view of the desktop.
type MeshViewState int

// The states of the mesh view.
const (
	MeshHidden MeshViewState = iota
	MeshComes                // a program samples the mesh
	MeshShown
)

// StudyView is one study with all that the session knows about it.
type StudyView struct {
	Entry                studybook.Entry
	Findings             []study.Finding
	Notices              []study.Finding // facts about openings that the user must know and that do not stop a run
	Freshness            studybook.Freshness
	Found                *studybook.RunSummary // a result on this computer that the document does not have, or nil
	Openings             []OpeningView
	DefaultWalls         int                           // count of faces without a condition or whole-face opening
	DefaultWallsKnown    bool                          // true once the body geometry has been read
	EstimatedCells       int                           // 0 when it is not known
	EstimatedMemoryBytes int64                         // 0 when it is not known
	BackgroundCellM      float64                       // 0 when it is not known
	Drafts               map[string]string             // control ID to the text that is not valid
	Typed                map[string]string             // control ID to the valid text as the user wrote it, for example "2."
	MissingViews         map[string]string             // view ID to the reason why it cannot be sampled
	ViewWarnings         map[string][]string           // view ID to warnings from the cached sample
	FaceAxes             map[study.PatchID]domain.Axis // round-face axes from the CAD kernel, in metres
	InsidePointM         *[3]float64                   // effective inside point in metres, or nil when not known
	CanContinue          bool                          // true when the last run can continue without re-meshing
}

// OpeningView is one opening with its measured size. The sizes are 0 without the geometry, and
// Known tells if the opening has a Reynolds number.
type OpeningView struct {
	Patch     study.PatchID
	Condition study.Condition // empty for an opening without one
	DiameterM float64
	SpeedMS   float64
	Reynolds  float64
	Origin    [3]float64 // area center of the lid in metres, or zero when not known
	Normal    [3]float64 // outward unit normal of the lid, or zero when not known
	Known     bool
}

// BodyChoice is one solid of the part.
type BodyChoice struct{ Key, Name string }

// StageStopping is the stage of a run between the stop of the user and its end.
const StageStopping = "Stopping"

// QueueItem is one waiting study in the run queue, in the order in which it will start.
type QueueItem struct {
	StudyID string
	Name    string
}

// RunView is the runs of the document. StudyID is "" while none of its studies runs. Waiting has
// the IDs of the studies whose run waits, and WaitingItems has their IDs and names in queue order.
// ClosedRun tells that they wait for the run of a document that is closed.
type RunView struct {
	StudyID, Stage string
	Waiting        []string
	WaitingItems   []QueueItem
	ClosedRun      bool
}

func (r RunView) isWaiting(studyID string) bool {
	return slices.Contains(r.Waiting, studyID) || slices.ContainsFunc(r.WaitingItems, func(item QueueItem) bool { return item.StudyID == studyID })
}

func (r RunView) waitingPosition(studyID string) (pos, total int) {
	if len(r.WaitingItems) != 0 {
		if i := slices.IndexFunc(r.WaitingItems, func(item QueueItem) bool { return item.StudyID == studyID }); i >= 0 {
			return i + 1, len(r.WaitingItems)
		}
	}
	if i := slices.Index(r.Waiting, studyID); i >= 0 {
		return i + 1, len(r.Waiting)
	}
	return 0, 0
}

func (v View) selected() (StudyView, bool) {
	for _, s := range v.Studies {
		if s.Entry.Study.ID == v.Selected {
			return s, true
		}
	}
	return StudyView{}, false
}

// The rows of the tree.
const (
	RootRow        = "flow"
	runtimeRow     = "runtime"
	emptyRow       = "empty"
	studyRow       = "study/"
	openingPrefix  = "opening/"
	wallPrefix     = "wall/"
	meshSizePrefix = meshPart + "/"
	fluidPart      = "fluid"
	openingsPart   = "openings"
	wallsPart      = "walls"
	meshPart       = "mesh"
	solvePart      = "solve"
	resultsPart    = "results"
)

// StudyRow is the ID of the row of a study.
//
//	row := panels.StudyRow("SABC") // "study/SABC"
func StudyRow(studyID string) string { return studyRow + studyID }

// OpeningRow is the ID of the row of an opening.
//
//	row := panels.OpeningRow("SABC", "L0001") // "study/SABC/opening/L0001"
func OpeningRow(studyID string, patch study.PatchID) string {
	return partRow(studyID, openingPrefix+string(patch))
}

// WallsRow is the ID of the row of the walls.
//
//	row := panels.WallsRow("SABC") // "study/SABC/walls"
func WallsRow(studyID string) string { return partRow(studyID, wallsPart) }

// WallRow is the ID of the row of a wall condition.
//
//	row := panels.WallRow("SABC", "F0001") // "study/SABC/wall/F0001"
func WallRow(studyID string, patch study.PatchID) string {
	return partRow(studyID, wallPrefix+string(patch))
}

// ParseWallRow extracts the study and face patch ID from a wall condition row.
//
//	studyID, patch, ok := panels.ParseWallRow("study/SABC/wall/F0001")
func ParseWallRow(row string) (studyID string, patch study.PatchID, isWall bool) {
	studyID, wall, ok := parsePrefixedRow(row, wallPrefix)
	return studyID, study.PatchID(wall), ok
}

// MeshSizeRow is the ID of the tree row for one local mesh size under a study's Mesh node.
//
//	row := panels.MeshSizeRow("SABC", "M1") // "study/SABC/mesh/M1"
func MeshSizeRow(studyID, id string) string {
	return partRow(studyID, meshSizePrefix+id)
}

// ParseMeshSizeRow extracts the study and local mesh size IDs from a local mesh row.
//
//	studyID, id, ok := panels.ParseMeshSizeRow("study/SABC/mesh/M1")
func ParseMeshSizeRow(row string) (studyID, id string, isLocal bool) {
	return parsePrefixedRow(row, meshSizePrefix)
}

func parsePrefixedRow(row, prefix string) (studyID, itemID string, ok bool) {
	rest, isStudy := strings.CutPrefix(row, studyRow)
	if !isStudy {
		return "", "", false
	}
	studyID, part, hasPart := strings.Cut(rest, "/")
	if !hasPart {
		return "", "", false
	}
	itemID, ok = strings.CutPrefix(part, prefix)
	if !ok || itemID == "" {
		return "", "", false
	}
	return studyID, itemID, true
}

// ShowsRun tells if a row is for the run of a study. A select of it shows the monitor again.
//
//	again := panels.ShowsRun("study/SABC/results") // true
func ShowsRun(row string) bool {
	return strings.HasPrefix(row, studyRow) && (strings.HasSuffix(row, "/"+solvePart) || strings.HasSuffix(row, "/"+resultsPart))
}

func partRow(studyID, part string) string { return studyRow + studyID + "/" + part }

// ParseRow reads the ID of a row. The study is "" for a row that belongs to no study, and the
// patch is "" for a row that is no opening.
//
//	studyID, patch := panels.ParseRow("study/SABC/opening/L0001")
func ParseRow(row string) (studyID string, patch study.PatchID) {
	rest, isStudy := strings.CutPrefix(row, studyRow)
	if !isStudy {
		return "", ""
	}
	studyID, part, _ := strings.Cut(rest, "/")
	opening, isOpening := strings.CutPrefix(part, openingPrefix)
	if !isOpening {
		return studyID, ""
	}
	return studyID, study.PatchID(opening)
}
