// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
	"oblikovati.org/flow/flow/vtp"
)

const (
	failedMeshView = "the mesh cannot be shown"

	sayNoMesh        = "This study has no mesh yet. Solve it first."
	sayMeshAfterRun  = "Flow shows the mesh after the end of the run."
	sayNoMeshFiles   = "The mesh of the last run is not on this computer. Solve again to see the mesh."
	sayNoRefusedMesh = "The last run has no refused mesh to permit."

	answerYes    = "Yes"
	answerCancel = "Cancel"
)

// meshView tracks the mesh edges and bad sets currently shown for one study.
type meshView struct {
	key     runKey
	run     studybook.RunSummary
	section *casegen.PlaneSample // nil for walls
	job     *meshJob
	content drawing
	partial bool
}

type meshJob struct {
	key     runKey
	studyID string
	run     studybook.RunSummary
	section *casegen.PlaneSample
	program foamrun.Runtime
	cancel  context.CancelFunc
}

type meshResult struct {
	graphics wire.SetClientGraphicsArgs
	partial  bool
}

func (s *studio) selectedStudy() (*openBook, *studybook.Entry, error) {
	if s.front == nil {
		return nil, nil, s.bench.say(sayNoPart)
	}
	entry, found := s.front.book.Find(s.front.selected)
	if !found {
		return nil, nil, s.bench.say(sayNoStudy)
	}
	return s.front, entry, nil
}

// showMesh hides any result picture and samples the mesh walls (or selected section) at time 0.
func (s *studio) showMesh() error {
	b, entry, err := s.selectedStudy()
	if entry == nil || err != nil {
		return err
	}
	program, run, reason := s.toShowMesh(b, *entry)
	if reason != "" {
		return s.bench.say(reason)
	}
	s.endDisplay()
	s.endPreview()
	sec := selectedMeshSection(b, *entry)
	s.startMeshView(b.keyOf(entry.Study.ID), *run, sec, program)
	return s.show()
}

func (s *studio) toShowMesh(b *openBook, e studybook.Entry) (foamrun.Runtime, *studybook.RunSummary, string) {
	if s.runs.busy(b.keyOf(e.Study.ID)) != nil {
		return nil, nil, sayMeshAfterRun
	}
	run := b.lastRun(e)
	if run == nil || run.Mesh.Cells <= 0 {
		return nil, nil, sayNoMesh
	}
	program, reason := s.programs.toRun()
	return program, run, reason
}

func selectedMeshSection(b *openBook, e studybook.Entry) *casegen.PlaneSample {
	studyID, viewID, isView := panels.ParseViewRow(b.row)
	if !isView || studyID != e.Study.ID {
		return nil
	}
	sec, ok := e.Views.FindSection(viewID)
	if !ok || sec.Normal == ([3]float64{}) {
		return nil
	}
	return &casegen.PlaneSample{
		Name:   sec.ID,
		Origin: domain.Point(sec.AtM),
		Normal: domain.Point(sec.Normal),
		SizeM:  sec.SizeM,
	}
}

func (s *studio) startMeshView(key runKey, run studybook.RunSummary, sec *casegen.PlaneSample, program foamrun.Runtime) {
	s.endMeshView()
	ctx, cancel := context.WithCancel(s.running)
	job := &meshJob{key: key, studyID: key.study, run: run, section: clonePlane(sec), program: program, cancel: cancel}
	s.meshView = &meshView{key: key, run: run, section: clonePlane(sec), job: job}
	deps := s.deps
	s.guard.Go("the mesh in the view", func() {
		defer cancel()
		made, err := job.take(ctx, deps)
		s.mail.post(s.request(failedMeshView, func() error { return s.meshSampled(job, made, err) }))
	})
}

func clonePlane(p *casegen.PlaneSample) *casegen.PlaneSample {
	if p == nil {
		return nil
	}
	copied := *p
	return &copied
}

func (j *meshJob) take(ctx context.Context, deps Deps) (meshResult, error) {
	root, err := deps.StoreRoot()
	if err != nil {
		return meshResult{}, err
	}
	store, err := pipeline.OpenStore(root)
	if err != nil {
		return meshResult{}, err
	}
	engine := pipeline.Engine{Runtime: j.program, Window: deps.Window, Runner: deps.Runner, Store: store}
	shapes, err := engine.MeshView(ctx, j.studyID, j.section)
	if err != nil {
		return meshResult{}, err
	}
	bad, err := pipeline.FindBadFaces(root, j.studyID)
	if err != nil {
		return meshResult{}, err
	}
	return buildMeshPicture(shapes, bad, j.section), nil
}

func buildMeshPicture(shapes map[string]vtp.PolyData, bad []pipeline.BadFaces, sec *casegen.PlaneSample) meshResult {
	var shape vtp.PolyData
	for _, s := range shapes {
		shape = s
		break
	}
	var focus *domain.Point
	if sec != nil {
		origin := sec.Origin
		focus = &origin
	}
	graphics, partial := picture.Mesh(shape, bad, focus, picture.Budget)
	return meshResult{graphics: graphics, partial: partial}
}

func (s *studio) meshSampled(j *meshJob, made meshResult, err error) error {
	if s.meshView == nil || s.meshView.job != j {
		return nil
	}
	s.meshView.job = nil
	if err == nil {
		s.meshView.content = drawing{graphics: made.graphics}
		s.meshView.partial = made.partial
		s.request(failedShow, s.show)()
		return nil
	}
	s.endMeshView()
	s.request(failedShow, s.show)()
	if refusal, refused := errors.AsType[pipeline.NotReadyError](err); refused {
		s.deps.Log.Info("the last run has no mesh to show", "error", refusal)
		return s.bench.say(sayNoMeshFiles)
	}
	return err
}

func (s *studio) hideMesh() error {
	s.endMeshView()
	return s.show()
}

func (s *studio) endMeshView() {
	if s.meshView == nil {
		return
	}
	if s.meshView.job != nil {
		s.meshView.job.cancel()
		s.meshView.job = nil
	}
	s.meshView = nil
}

func (s *studio) endMeshViewOf(key runKey) {
	if s.meshView != nil && s.meshView.key == key {
		s.endMeshView()
	}
}

// reviewMeshView clears meshView when the user switches studies/documents or re-samples
// when the selected section changes while mesh view is active.
func (s *studio) reviewMeshView() {
	m := s.meshView
	if m == nil {
		return
	}
	entry := s.entryInFront(m.key)
	if entry == nil {
		s.endMeshView()
		return
	}
	last := s.front.lastRun(*entry)
	if last == nil || !sameRun(m.run, *last) {
		s.endMeshView()
		return
	}
	sec := selectedMeshSection(s.front, *entry)
	if !reflect.DeepEqual(m.section, sec) {
		if program, reason := s.programs.toRun(); reason == "" {
			s.startMeshView(m.key, *last, sec, program)
		}
	}
}

func (s *studio) meshState() (panels.MeshViewState, bool) {
	switch {
	case s.meshView == nil:
		return panels.MeshHidden, false
	case s.meshView.job != nil:
		return panels.MeshComes, false
	default:
		return panels.MeshShown, s.meshView.partial
	}
}

func (s *studio) showMeshPicture() error {
	var content drawing
	if s.meshView != nil {
		content = s.meshView.content
	}
	return s.bench.mesh.show(s.bench.link, s.front.document.ID, content)
}

// askRunRefusedMesh prompts the user with the failed checkMesh lines before permitting
// the exact refused mesh key and starting a solve.
func (s *studio) askRunRefusedMesh() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	run := b.lastRun(*entry)
	if run == nil || run.Mesh.Cells <= 0 || run.Mesh.OK || run.MeshKey == "" {
		return s.bench.say(sayNoRefusedMesh)
	}
	return s.promptRefusedMesh(b.document.ID, entry.Study.ID, *run)
}

func (s *studio) promptRefusedMesh(docID uint64, studyID string, run studybook.RunSummary) error {
	id := fmt.Sprintf("flow.refusedMesh/%d/%s", docID, studyID)
	s.questions[id] = promptAction{
		failure: failedSolve,
		handle: func(answer string) error {
			if answer != answerYes {
				return nil
			}
			return s.permitRefusedMeshAndSolve(docID, studyID, run.MeshKey)
		},
	}
	_, err := s.bench.link.Client().Messages().ShowPrompt(wire.ShowPromptArgs{
		ID: id, Message: refusedMeshQuestion(run), Buttons: []string{answerYes, answerCancel}, Default: 1,
	})
	return err
}

func refusedMeshQuestion(run studybook.RunSummary) string {
	checks := strings.Join(run.Mesh.FailedChecks, "\n")
	if checks != "" {
		checks = "\n\n" + checks
	}
	return "checkMesh did not accept this mesh. Run with this mesh anyway? Results will be marked as bad mesh." + checks
}

func (s *studio) permitRefusedMeshAndSolve(docID uint64, studyID, meshKey string) error {
	b := s.front
	if b == nil || b.document.ID != docID || b.locked != "" {
		return nil
	}
	entry, found := b.book.Find(studyID)
	if !found {
		return nil
	}
	entry.Study.Mesh.RefusedMesh = meshKey
	if err := s.save(b); err != nil {
		return err
	}
	return s.solve()
}
