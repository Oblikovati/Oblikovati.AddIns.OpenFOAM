// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"math"
	"os"
	"path/filepath"
	"strconv"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
	"oblikovati.org/flow/flow/vtp"
)

// liveSurfaceSample is a wall surface VTP read from postProcessing/surfaces/<time>/walls.vtp.
type liveSurfaceSample struct {
	time  string
	shape vtp.PolyData
}

// surfaceWatcher tracks the newest write-time folder in postProcessing/surfaces/.
type surfaceWatcher struct {
	folder     string
	lastTime   float64
	hasSurface bool
}

// next returns the newest readable walls.vtp strictly newer than the last read time.
// Partial or unreadable files do not advance lastTime so the next tick retries them.
func (w *surfaceWatcher) next() *liveSurfaceSample {
	bestName, bestTime, found := w.newestFile()
	if !found {
		return nil
	}
	path := filepath.Join(w.folder, filepath.FromSlash(casegen.LiveSurfaceFile(bestName)))
	shape, ok := readLiveVTP(path)
	if !ok {
		return nil
	}
	w.lastTime, w.hasSurface = bestTime, true
	return &liveSurfaceSample{time: bestName, shape: shape}
}

func (w *surfaceWatcher) newestFile() (bestName string, bestTime float64, found bool) {
	base := filepath.Join(w.folder, filepath.FromSlash(casegen.LiveSurfaceFolder))
	entries, err := os.ReadDir(base)
	if err != nil {
		return "", 0, false
	}
	for _, e := range entries {
		t, ok := parseWriteTime(e)
		if !ok || (w.hasSurface && t <= w.lastTime) || (found && t <= bestTime) {
			continue
		}
		if hasWallsFile(filepath.Join(base, e.Name(), "walls.vtp")) {
			bestName, bestTime, found = e.Name(), t, true
		}
	}
	return bestName, bestTime, found
}

func parseWriteTime(e os.DirEntry) (float64, bool) {
	if !e.IsDir() {
		return 0, false
	}
	v, err := strconv.ParseFloat(e.Name(), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	return v, true
}

func hasWallsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func readLiveVTP(path string) (vtp.PolyData, bool) {
	file, err := os.Open(path)
	if err != nil {
		return vtp.PolyData{}, false
	}
	defer func() { _ = file.Close() }()
	shape, err := vtp.Read(file)
	if err != nil || len(shape.Points) == 0 || len(shape.Triangles) == 0 {
		return vtp.PolyData{}, false
	}
	return shape, true
}

// liveSurface caches the live wall surface mesh and its latest colored drawing for a running study.
type liveSurface struct {
	time    string
	shape   vtp.PolyData
	mesh    picture.SurfaceMesh
	qty     studybook.Quantity
	name    string
	content drawing
}

// updateLiveSurface updates r.live only while r is the active running study.
func (s *studio) updateLiveSurface(r *flowRun, sample liveSurfaceSample) {
	if r != s.runs.current || (r.phase != runGoes && r.phase != runStops) {
		return
	}
	mesh, ok := prepareLiveMesh(r.live, sample.shape)
	if !ok {
		return
	}
	qty, name := s.liveChoice(r)
	content, ok := colorLiveSurface(mesh, sample.shape, r.entry.Study, qty, name)
	if !ok {
		return
	}
	r.live = &liveSurface{time: sample.time, shape: sample.shape, mesh: mesh, qty: qty, name: name, content: content}
}

func prepareLiveMesh(prev *liveSurface, shape vtp.PolyData) (picture.SurfaceMesh, bool) {
	if prev != nil && prev.mesh.SameGeometry(shape) {
		return prev.mesh, true
	}
	mesh, err := picture.PrepareSurface(wallsSample, shape, picture.Budget)
	return mesh, err == nil
}

func (s *studio) liveChoice(r *flowRun) (studybook.Quantity, string) {
	entry := s.entryInFront(r.key)
	if entry == nil {
		return liveQuantity(r.entry.Views.EffectiveQuantity()), r.entry.Study.Name
	}
	return liveQuantity(entry.Views.EffectiveQuantity()), entry.Study.Name
}

// liveQuantity falls back from Shear to Pressure because walls.vtp contains only p and U.
func liveQuantity(qty studybook.Quantity) studybook.Quantity {
	if qty == studybook.Speed {
		return studybook.Speed
	}
	return studybook.Pressure
}

func colorLiveSurface(mesh picture.SurfaceMesh, shape vtp.PolyData, of study.Study, qty studybook.Quantity, name string) (drawing, bool) {
	shown, refPa, unitPa, err := quantityShown(qty, of, studybook.RunSummary{})
	if err != nil {
		return drawing{}, false
	}
	shown.Study, shown.Running = name, true
	values, err := fieldValues(shape, of, qty, unitPa, refPa)
	if err != nil {
		return drawing{}, false
	}
	graphics, legend, err := mesh.Color(values, shown)
	if err != nil {
		return drawing{}, false
	}
	return drawing{graphics: graphics, legend: &legend}, true
}

// liveDrawing returns the live viewport graphics for the currently selected running study,
// or an empty drawing when no live surface should be displayed.
func (s *studio) liveDrawing() drawing {
	if s.front == nil || s.meshView != nil || s.preview != nil {
		return drawing{}
	}
	r := s.runs.current
	if r == nil || r.live == nil || r.key != s.front.keyOf(s.front.selected) {
		return drawing{}
	}
	if r.phase != runGoes && r.phase != runStops {
		return drawing{}
	}
	qty, name := s.liveChoice(r)
	if r.live.qty != qty || r.live.name != name {
		if updated, ok := colorLiveSurface(r.live.mesh, r.live.shape, r.entry.Study, qty, name); ok {
			r.live.qty, r.live.name, r.live.content = qty, name, updated
		}
	}
	return r.live.content
}
