// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"oblikovati.org/flow/flow/foamlog"
)

type timeFolder struct {
	name  string
	value float64
}

// MonitorFiles returns existing paths to fileName across all numeric start-time folders
// under postProcessing/<monitor>/, sorted by start time ascending.
//
//	files := pipeline.MonitorFiles(caseDir, "residuals", "solverInfo.dat")
func MonitorFiles(caseFolder, monitor, fileName string) []string {
	base := filepath.Join(caseFolder, "postProcessing", monitor)
	dirs := sortedTimeFolders(base)
	var files []string
	for _, d := range dirs {
		full := filepath.Join(base, d.name, fileName)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			files = append(files, full)
		}
	}
	return files
}

// MonitorRows reads fileName across all numeric start-time folders of monitor in ascending
// start-time order and merges their rows. When a later start time repeats a timestamp, the
// later row wins.
//
//	rows, err := pipeline.MonitorRows(caseDir, "openingPressure_L0001", "surfaceFieldValue.dat")
func MonitorRows(caseFolder, monitor, fileName string) ([]foamlog.Row, error) {
	var all []foamlog.Row
	var errs []error
	for _, path := range MonitorFiles(caseFolder, monitor, fileName) {
		rows, err := foamlog.NewTail(path).Next()
		if err != nil {
			errs = append(errs, err)
		}
		all = mergeMonitorRows(all, rows)
	}
	slices.SortStableFunc(all, func(a, b foamlog.Row) int { return cmp.Compare(a.Time, b.Time) })
	return all, errors.Join(errs...)
}

func sortedTimeFolders(base string) []timeFolder {
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil
	}
	var dirs []timeFolder
	for _, e := range entries {
		if v, ok := parseTimeFolder(e); ok {
			dirs = append(dirs, timeFolder{name: e.Name(), value: v})
		}
	}
	slices.SortFunc(dirs, func(a, b timeFolder) int {
		return cmp.Or(cmp.Compare(a.value, b.value), cmp.Compare(a.name, b.name))
	})
	return dirs
}

func parseTimeFolder(e fs.DirEntry) (float64, bool) {
	if !e.IsDir() {
		return 0, false
	}
	v, err := strconv.ParseFloat(e.Name(), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	return v, true
}

func mergeMonitorRows(all, next []foamlog.Row) []foamlog.Row {
	if len(next) == 0 {
		return all
	}
	index := make(map[float64]int, len(all))
	for i, r := range all {
		index[r.Time] = i
	}
	for _, r := range next {
		if i, exists := index[r.Time]; exists {
			all[i] = r
			continue
		}
		index[r.Time] = len(all)
		all = append(all, r)
	}
	return all
}

// cleanRestartMonitors removes postProcessing/*/<startTime>/ before restarting from
// startTime so OpenFOAM writes <file>.dat cleanly instead of <file>_<startTime>.dat.
func cleanRestartMonitors(caseFolder, startTime string) error {
	if !filepath.IsLocal(startTime) || startTime == "" || startTime == "." {
		return fmt.Errorf("restart startTime %q: expected a local time folder name", startTime)
	}
	postDir := filepath.Join(caseFolder, "postProcessing")
	entries, err := os.ReadDir(postDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read postProcessing folder %q: %w", postDir, err)
	}
	var errs []error
	for _, e := range entries {
		if e.IsDir() {
			errs = append(errs, os.RemoveAll(filepath.Join(postDir, e.Name(), startTime)))
		}
	}
	return errors.Join(errs...)
}
