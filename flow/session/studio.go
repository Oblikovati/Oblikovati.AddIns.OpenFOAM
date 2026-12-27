// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/guard"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

// The messages about a request that has nothing to work on.
const (
	sayNoPart    = "Open a part to use Flow."
	sayNoStudy   = "Select a study in the tree."
	sayNoOpening = "Select an opening in the tree."
	sayNoRow     = "This row is not there any more."
)

// studio has the studies of the open documents, and shows those of the part in front on the
// workbench. Only the goroutine of the mailbox uses it.
type studio struct {
	deps         Deps
	mail         *mailbox
	guard        *guard.Guard
	running      context.Context
	bench        *workbench
	books        map[uint64]*openBook // for each document that was in front
	front        *openBook            // nil when no part is in front, or the workbench is closed
	typing       *typing              // nil when no key waits for a save
	partPause    *time.Timer          // nil when the part did not change a short time ago
	reading      bool                 // a worker reads the geometry
	cores        int                  // physical cores cached from a worker, or 0
	programs     programs
	runs         runQueue
	held         heldResults
	display      *display                        // nil when the user wants no picture of a result
	meshView     *meshView                       // nil when the user wants no mesh edges in the view
	leakView     *leakView                       // nil when no leak path is shown or loading
	preview      *previewView                    // nil when the domain preview is hidden
	clearedLeaks map[runKey]studybook.RunSummary // leak runs dismissed by a new opening or run
	questions    map[string]promptAction         // the open questions to the user

	opening    *openingTool   // nil when the user adds no opening
	wall       *wallTool      // nil when the user adds no wall condition
	localMesh  *localMeshTool // nil when the user adds no local mesh size
	stream     *streamTool    // nil when the user places no streamline start
	probe      *probeTool     // nil when the user reads no probe value
	force      *forceTool     // nil when the user picks no force faces
	ownCancels map[string]int // per pick ID: picks that Flow ended whose events are on the way
}

// aside does slow work in a worker. The worker gives the work that brings its result to the
// goroutine of the mailbox, or nil. It must not use the studio.
func (s *studio) aside(task string, work func() func()) {
	ended := s.mail.expect()
	s.guard.Go(task, func() {
		defer ended()
		if then := work(); then != nil {
			s.mail.post(then)
		}
	})
}

// open enters the workbench with a part. In an open workbench it shows closed surfaces again,
// also with a different document in front.
func (s *studio) open() error {
	if err := s.look(); err != nil {
		return err
	}
	if s.front == nil && !s.bench.inside {
		return s.bench.say(sayNoPart)
	}
	if err := s.bench.open(s.view()); err != nil {
		return err
	}
	s.searchPrograms()
	return s.show()
}

func (s *studio) finish() error {
	saveErr := s.flush()
	err := s.bench.finish()
	return errors.Join(saveErr, err, s.leave())
}

// leave forgets the document in front of a closed workbench, and ends the tool. The next open
// reads the document again.
func (s *studio) leave() error {
	if s.bench.inside {
		return nil
	}
	s.front = nil
	s.endDisplay()
	s.endMeshView()
	s.endLeakView()
	s.endPreview()
	return s.endPickTools()
}

func (s *studio) endPickTools() error {
	return errors.Join(s.endOpening(), s.endOtherPickTools())
}

func (s *studio) endOtherPickTools() error {
	return errors.Join(s.endWallTool(), s.endLocalMeshTool(), s.endStreamTool(), s.endProbeTool(), s.endForceTool())
}

func (s *studio) follow(told string) error {
	entered, err := s.bench.follow(told)
	if err == nil && entered {
		return s.open()
	}
	if !s.bench.inside {
		err = errors.Join(err, s.flush())
	}
	return errors.Join(err, s.leave())
}

// show waits for the end of the typing, because a new window could overwrite the next key.
func (s *studio) show() error {
	if s.typing != nil {
		return nil
	}
	s.takeResults()
	s.measure()
	s.reviewDisplay()
	s.reviewMeshView()
	s.reviewLeakView()
	s.reviewPreview()
	return errors.Join(s.showOpening(), s.showWallTool(), s.showLocalMeshTool(), s.showStreamTool(), s.showProbeTool(), s.showForceTool(), s.bench.show(s.view()), s.showMonitor(), s.showDrawings())
}

// selectRow is a click in the tree, which also shows a closed inspector again. A row about the
// run shows the monitor.
func (s *studio) selectRow(row string) error {
	err := s.flush()
	s.bench.reopenInspector()
	if panels.ShowsRun(row) {
		s.bench.reopenMonitor()
	}
	s.choose(row)
	return errors.Join(err, s.show())
}

// choose selects a row, and is false when it is not there any more. Without a part in front,
// only the rows above the studies are there.
func (s *studio) choose(row string) bool {
	if s.front == nil {
		id, _ := panels.ParseRow(row)
		return id == ""
	}
	return s.front.choose(row)
}

// workOnRow is an item in the menu of a row. The menu can be from an earlier tree, and the work
// must not go to the selected study then.
func (s *studio) workOnRow(row string, work func(*studio) error) error {
	if !s.choose(row) {
		return errors.Join(s.bench.say(sayNoRow), s.show())
	}
	return work(s)
}

func (s *studio) view() panels.View {
	v := panels.View{
		Row: panels.RootRow, Runtimes: s.programs.labels(), Runtime: s.programs.chosen,
		Searching: s.programs.searching, Problem: s.programs.problem,
	}
	b := s.front
	if b == nil {
		return v
	}
	v.Document, v.ReadOnly, v.Selected, v.Row, v.Bodies = b.document.Name, b.locked, b.selected, b.row, b.bodies
	v.Run, v.Pressure, v.SelectedValue = s.runView(), s.pressureState(), b.selectedValue
	v.Mesh, v.MeshPartial = s.meshState()
	v.Preview = s.previewActive()
	for _, e := range b.book.Entries {
		v.Studies = append(v.Studies, s.studyViewOf(b, e))
	}
	return v
}

func (s *studio) studyViewOf(b *openBook, e studybook.Entry) panels.StudyView {
	shown := b.studyView(e, s.cores)
	shown.InsidePointM = s.shownInsidePoint(b, e)
	shown.Findings = append(shown.Findings, s.insidePointFindings(b, e)...)
	shown.MissingViews = s.missingViews(b, e)
	shown.ViewWarnings = s.viewWarnings(b, e)
	shown.CanContinue = s.canContinue(b, e)
	if s.runs.busy(b.keyOf(e.Study.ID)) == nil { // the run replaces the result on this computer
		shown.Found = b.offer(e)
	}
	return shown
}

func (s *studio) canContinue(b *openBook, e studybook.Entry) bool {
	if e.Run == nil || e.Run.MeshKey == "" {
		return false
	}
	if e.Run.Outcome != pipeline.Stopped && e.Run.Outcome != pipeline.NotConverged {
		return false
	}
	r, known := b.readingFor(e)
	if !known {
		return false
	}
	return r.currentMeshKey(e.Study, s.programs.chosenVersion()) == e.Run.MeshKey
}

func (b *openBook) studyView(e studybook.Entry, cores int) panels.StudyView {
	shown := panels.StudyView{Entry: e, Findings: b.findings(e), Notices: b.notices(e), Freshness: b.freshness(e)}
	shown.Typed, shown.Drafts = b.sortTexts(e)
	shown.Openings = b.openingViews(e)
	shown.FaceAxes = b.faceAxesFor(e)
	if r, known := b.readingFor(e); known {
		if size, ok := r.sizing(e.Study); ok {
			shown.EstimatedCells = size.EstimatedCells
			ranks := pipeline.DefaultRanks(max(cores, 1), size.EstimatedCells)
			shown.EstimatedMemoryBytes = casegen.EstimateMemoryBytes(size, ranks)
		}
		shown.BackgroundCellM = r.backgroundCellM(e.Study)
		shown.DefaultWalls = len(r.defaultWalls(e.Study))
		shown.DefaultWallsKnown = true
	}
	return shown
}
