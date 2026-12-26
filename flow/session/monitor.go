// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

const (
	// monitorPause is the time between two changes of the monitor. Each one makes the window of
	// the host work, and the plot goes to it as a whole.
	monitorPause = time.Second
	// maxPoints is the largest number of points of one curve.
	maxPoints = 2000
)

// pulse is the last progress that the engine told. The engine calls beat from its goroutines.
type pulse struct {
	mu                 sync.Mutex
	stage              string
	iteration, maximum int
}

func (p *pulse) beat(stage string, iteration, maximum int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stage, p.iteration, p.maximum = stage, iteration, maximum
}

func (p *pulse) observe() observation {
	p.mu.Lock()
	defer p.mu.Unlock()
	return observation{stage: p.stage, iteration: p.iteration, maximum: p.maximum}
}

// observation is what a worker found since the observation before it.
type observation struct {
	stage              string
	iteration, maximum int
	names              []string // of the columns of the residual file
	rows               []foamlog.Row
	lines              []string // of the logs
}

// watch looks at the files of the case until the run ends, and one time after that.
func (w *runWorker) watch(folder string, ended <-chan struct{}) {
	ticks, stop := w.deps.Every(monitorPause)
	defer stop()
	eyes := newCaseEyes(folder, w.continueRun)
	for goesOn := true; goesOn; {
		select {
		case <-ended:
			goesOn = false
		case <-ticks:
		}
		if found := w.pulse.observe(); found.stage != "" { // the folder still has the case before it
			w.tell(eyes.look(found))
			dropTick(ticks)
		}
	}
}

// dropTick is for a tick that came while the host was slow. Without it, two changes would
// follow each other at once.
func dropTick(ticks <-chan time.Time) {
	select {
	case <-ticks:
	default:
	}
}

// tell waits until the monitor shows the observation, so that a slow host gets no queue of
// them. The end of the session drops the work that waits.
func (w *runWorker) tell(o observation) {
	shown := make(chan struct{})
	posted := w.mail.post(func() {
		defer close(shown)
		w.seen(o)
	})
	if !posted {
		return
	}
	select {
	case <-shown:
	case <-w.running.Done():
	}
}

// caseEyes reads the files that the programs of a run write.
type caseEyes struct {
	folder       string
	residualPath string
	residuals    *foamlog.Tail
	names        []string
	logs         []*foamlog.LogTail // in the order of the programs
}

// newCaseEyes also looks for the logs of a run on many ranks: the engine decides the number after
// the mesh. A log that does not come gives no lines.
func newCaseEyes(folder string, continueRun bool) *caseEyes {
	path := filepath.Join(folder, filepath.FromSlash(casegen.ResidualFile))
	eyes := &caseEyes{folder: folder, residualPath: path, residuals: foamlog.NewTail(path)}
	steps := casegen.LoggedSteps()
	if continueRun {
		steps = []casegen.Step{casegen.DecomposeLatest, casegen.SimpleFoam, casegen.ReconstructPar}
	}
	for _, step := range steps {
		eyes.logs = append(eyes.logs, foamlog.NewLogTail(filepath.Join(folder, pipeline.LogFile(step))))
	}
	return eyes
}

// look adds the new rows and lines. A file that cannot be read changes only the monitor: the
// outcome comes from the evidence of the engine. The rows before a bad line are correct.
func (e *caseEyes) look(o observation) observation {
	o.rows = e.nextResidualRows()
	if len(o.rows) != 0 && e.names == nil {
		e.names, _ = foamlog.Columns(e.residualPath)
	}
	o.names = e.names
	for _, log := range e.logs {
		lines, _ := log.Next()
		o.lines = append(o.lines, lines...)
	}
	return o
}

func (e *caseEyes) nextResidualRows() []foamlog.Row {
	rows, _ := e.residuals.Next()
	files := pipeline.MonitorFiles(e.folder, casegen.ResidualMonitor, casegen.ResidualFileName)
	if len(files) == 0 || files[len(files)-1] == e.residualPath {
		return rows
	}
	e.residualPath = files[len(files)-1]
	e.residuals = foamlog.NewTail(e.residualPath)
	if names, err := foamlog.Columns(e.residualPath); err == nil {
		e.names = names
	}
	more, _ := e.residuals.Next()
	return append(rows, more...)
}

// progress is what the session knows about a run for the monitor.
type progress struct {
	stage              string
	iteration, maximum int
	residuals          []panels.Series
	log                []string
}

func (s *studio) observed(r *flowRun, o observation) {
	r.add(o)
	s.request(failedShow, s.showRun)()
}

func (p *progress) add(o observation) {
	p.stage, p.iteration, p.maximum = o.stage, max(p.iteration, o.iteration), o.maximum
	if len(o.rows) != 0 { // the engine looks at the same file, but not at the same time
		p.iteration = max(p.iteration, int(o.rows[len(o.rows)-1].Time))
	}
	p.addLines(o.lines)
	for _, column := range residualColumns(o.names) {
		p.addPoints(column, o.rows)
	}
}

func (p *progress) addLines(lines []string) {
	p.log = append(p.log, lines...)
	p.log = slices.Clone(p.log[max(0, len(p.log)-panels.MonitorLines):])
}

// close adds the reason of a fault. The log of a program that did not start is empty, and the
// document takes no detail of a fault. The reason has the names of the user. The detail is a text
// of OpenFOAM, whose names are those of the log above it.
func (p *progress) close(of study.Study, report pipeline.Report, err error) {
	p.stage = string(report.Outcome)
	if err != nil {
		p.stage = string(pipeline.Failed)
		p.addLines(strings.Split("Flow: "+err.Error(), "\n"))
		return
	}
	if len(report.Stages) == 0 || report.Outcome == pipeline.Complete || report.Outcome == pipeline.Stopped {
		return
	}
	last := report.Stages[len(report.Stages)-1]
	last.Reason = panels.EngineText(last.Reason, of)
	if last.Fatal != nil { // the log has the detail already
		last.Detail = ""
	}
	p.addLines(strings.Split("Flow: "+last.Text(), "\n"))
}

// residualColumn is one column of the residual file that the plot shows.
type residualColumn struct {
	index int
	name  string
}

// firstResidual ends the name of the column that the solver compares with the target. The
// others are the residual after the linear solver, the number of its iterations, and its name.
const firstResidual = "_initial"

// residualColumns gives all columns of a file without such names.
func residualColumns(names []string) []residualColumn {
	var all, first []residualColumn
	for i, name := range names {
		all = append(all, residualColumn{i, name})
		if field, isFirst := strings.CutSuffix(name, firstResidual); isFirst {
			first = append(first, residualColumn{i, field})
		}
	}
	if len(first) != 0 {
		return first
	}
	return all
}

func (p *progress) addPoints(column residualColumn, rows []foamlog.Row) {
	i := slices.IndexFunc(p.residuals, func(s panels.Series) bool { return s.Name == column.name })
	if i < 0 {
		i = len(p.residuals)
		p.residuals = append(p.residuals, panels.Series{Name: column.name})
	}
	curve := p.residuals[i]
	for _, row := range rows {
		if column.index < len(row.Values) {
			curve.X, curve.Y = append(curve.X, row.Time), append(curve.Y, row.Values[column.index])
		}
	}
	p.residuals[i] = thinned(curve)
}

// thinned removes each second point of the older half until the curve is short enough. The
// newest points stay complete, because the user looks at them.
func thinned(s panels.Series) panels.Series {
	for len(s.X) > maxPoints {
		half := len(s.X) / 2
		short := panels.Series{Name: s.Name}
		for i := range s.X {
			if i >= half || i%2 == 0 {
				short.X, short.Y = append(short.X, s.X[i]), append(short.Y, s.Y[i])
			}
		}
		s = short
	}
	return s
}

// monitorWindow is the monitor in the desktop.
type monitorWindow struct {
	watched     bool // the window can be in the desktop
	unwatched   bool // the user closed it, or the host refused it
	sentMonitor wire.DockableWindowSpec
}

// showMonitor removes the window when the selected study has no run to show.
func (s *studio) showMonitor() error {
	r := s.shownRun()
	if r == nil || !s.bench.inside {
		return s.bench.removeMonitor()
	}
	v := panels.MonitorView{
		Study: r.entry.Study.Name, Stage: r.stageText(), Iteration: r.iteration, Maximum: r.maximum, Residuals: r.residuals, Log: r.log,
		Running: r.phase == runGoes || r.phase == runStops, Waiting: r.phase == runWaits,
	}
	if entry, found := s.front.book.Find(r.key.study); found {
		v.Study = entry.Study.Name
	}
	return s.bench.sendMonitor(panels.Monitor(v))
}

// sendMonitor makes at most one call. After an error the window gets nothing more until the
// user asks for it, because the next observation comes in a second.
func (w *workbench) sendMonitor(window wire.DockableWindowSpec) error {
	if w.unwatched {
		return nil
	}
	err := w.changeMonitor(window)
	w.sentMonitor = window
	if err != nil {
		w.unwatched, w.sentMonitor = true, wire.DockableWindowSpec{}
	}
	return err
}

func (w *workbench) changeMonitor(window wire.DockableWindowSpec) error {
	host := w.link.Client().DockableWindows()
	changed, possible := panels.PatchOf(w.sentMonitor, window)
	if possible && w.watched {
		if len(changed) == 0 {
			return nil
		}
		_, err := host.PatchControls(panels.MonitorWindow, changed)
		return err
	}
	_, err := host.Set(window)
	w.watched = w.watched || wasSent(err)
	return err
}

func (w *workbench) removeMonitor() error {
	if !w.watched {
		return nil
	}
	_, err := w.link.Client().DockableWindows().Delete(panels.MonitorWindow)
	w.watched, w.sentMonitor = !wasSent(err), wire.DockableWindowSpec{}
	return err
}

// reopenMonitor is for a Solve, and for a select of a row that is about the run.
func (w *workbench) reopenMonitor() {
	if w.unwatched {
		w.unwatched, w.sentMonitor = false, wire.DockableWindowSpec{}
	}
}

// monitorChanged follows the user. The event of an own removal comes after it, and is no wish
// of the user.
func (w *workbench) monitorChanged(visible bool) {
	if visible || w.watched {
		w.unwatched = !visible
	}
}
