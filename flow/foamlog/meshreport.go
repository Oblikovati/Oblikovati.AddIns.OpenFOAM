// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// LayerRow is one patch in the layer table of snappyHexMesh.
type LayerRow struct {
	Patch            string  `json:"patch"`
	Faces            int     `json:"faces"`
	Requested        float64 `json:"requested"`        // layers
	Obtained         float64 `json:"obtained"`         // layers, the mean over the faces
	ThicknessPercent float64 `json:"thicknessPercent"` // of the requested thickness
}

// MeshReport is what the logs tell about a mesh.
type MeshReport struct {
	OK                      bool       `json:"ok"`
	Cells                   int        `json:"cells"`
	MaxNonOrthogonalityDeg  float64    `json:"maxNonOrthogonalityDeg,omitempty"`
	MeanNonOrthogonalityDeg float64    `json:"meanNonOrthogonalityDeg,omitempty"`
	MaxSkewness             float64    `json:"maxSkewness,omitempty"`
	SevereFaces             int        `json:"severeFaces,omitempty"` // above 70 degrees
	FailedChecks            []string   `json:"failedChecks"`
	Layers                  []LayerRow `json:"layers"` // from ReadLayers; ReadCheckMesh leaves it empty
}

// ReadCheckMesh reads a checkMesh log. A log without a verdict is an error. One
// failed verdict makes the mesh bad, also when the log has "Mesh OK." too.
//
//	report, err := foamlog.ReadCheckMesh(logFile)
func ReadCheckMesh(log io.Reader) (MeshReport, error) {
	check := &meshCheck{}
	if err := forEachLine(log, check.visit); err != nil {
		return MeshReport{}, err
	}
	return check.result()
}

type meshCheck struct {
	report         MeshReport
	passed, failed bool // verdicts seen
	err            error
}

func (c *meshCheck) visit(line string) bool {
	text := strings.TrimSpace(line)
	switch {
	case text == "Mesh OK.":
		c.passed = true
	case strings.HasPrefix(text, "Failed ") && strings.HasSuffix(text, " mesh checks."):
		c.failed = true
	case strings.HasPrefix(text, "***"):
		c.report.FailedChecks = append(c.report.FailedChecks, text)
	case strings.HasPrefix(text, "cells:"):
		c.readCells(text)
	}
	if c.err == nil {
		c.readMeshNumber(text)
	}
	return c.err == nil
}

func (c *meshCheck) readCells(text string) {
	cells, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(text, "cells:")))
	if err != nil {
		c.err = fmt.Errorf("checkMesh line %q: expected a whole number of cells", text)
	}
	c.report.Cells = cells
}

func (c *meshCheck) result() (MeshReport, error) {
	if c.err != nil {
		return MeshReport{}, c.err
	}
	c.report.OK = c.passed && !c.failed
	if !c.passed && !c.failed {
		return c.report, fmt.Errorf("checkMesh log has no verdict: expected \"Mesh OK.\" or \"Failed N mesh checks.\"")
	}
	return c.report, nil
}

// The parts of the layer table, in the order of the log.
const (
	beforeTable = iota
	inTitle     // the header lines down to the dashes
	inRows
	afterTable
)

type layerTable struct {
	part int
	rows []LayerRow
	err  error
}

// ReadLayers reads the last layer table of a snappyHexMesh log. A run without
// layers has no table and gives no rows.
//
//	rows, err := foamlog.ReadLayers(logFile)
func ReadLayers(log io.Reader) ([]LayerRow, error) {
	table := &layerTable{}
	if err := forEachLine(log, table.visit); err != nil {
		return nil, err
	}
	if table.err == nil && table.part != beforeTable && len(table.rows) == 0 {
		table.err = fmt.Errorf("layer table has a header and 0 rows: expected a line of dashes and one row for each patch")
	}
	return table.rows, table.err
}

func (t *layerTable) visit(line string) bool {
	switch {
	case strings.HasPrefix(line, "patch faces") && strings.Contains(line, "overall thickness"):
		t.part, t.rows = inTitle, nil
	case t.part == inTitle && strings.HasPrefix(line, "-----"):
		t.part = inRows
	case t.part == inRows && strings.TrimSpace(line) == "":
		t.part = afterTable
	case t.part == inRows:
		row, err := parseLayerRow(line)
		t.rows, t.err = append(t.rows, row), err
	}
	return t.err == nil
}

func parseLayerRow(line string) (LayerRow, error) {
	bad := fmt.Errorf("layer row %q: expected patch, faces, target layers, mesh layers, thickness, percent", line)
	fields := strings.Fields(line)
	if len(fields) != 6 {
		return LayerRow{}, bad
	}
	var numbers [5]float64
	for i, field := range fields[1:] {
		value, err := strconv.ParseFloat(field, 64)
		if err != nil {
			return LayerRow{}, bad
		}
		numbers[i] = value
	}
	return LayerRow{Patch: fields[0], Faces: int(numbers[0]), Requested: numbers[1],
		Obtained: numbers[2], ThicknessPercent: numbers[4]}, nil
}

// LeakPathFile gives the file with the path through a hole in the geometry, as the
// log names it: usually an absolute path as the program sees the case folder. It is
// false for a log without a leak, and for a log that cannot be read.
//
//	file, leaks := foamlog.LeakPathFile(logFile)
func LeakPathFile(log io.Reader) (string, bool) {
	path, found := "", false
	err := forEachLine(log, func(line string) bool {
		rest, ok := strings.CutPrefix(line, "Dumped leak path to ")
		if ok {
			path, found = strings.Trim(rest, `" `), true
		}
		return !found
	})
	return path, found && err == nil
}
