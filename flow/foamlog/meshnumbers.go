// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog

import (
	"fmt"
	"strconv"
	"strings"
)

// readMeshNumber parses the non-orthogonality, severe-face, and skewness lines
// written by checkMesh in polyMeshCheck.C.
func (c *meshCheck) readMeshNumber(text string) {
	trimmed := strings.TrimSpace(strings.TrimLeft(text, "*"))
	switch {
	case strings.HasPrefix(trimmed, "Mesh non-orthogonality Max:"):
		c.readNonOrthogonality(text, trimmed)
	case strings.HasPrefix(trimmed, "Number of severely non-orthogonal"):
		c.readSevereFaces(text, trimmed)
	case strings.HasPrefix(trimmed, "Max skewness ="):
		c.readSkewness(text, trimmed)
	}
}

func (c *meshCheck) readNonOrthogonality(raw, trimmed string) {
	rest := strings.TrimPrefix(trimmed, "Mesh non-orthogonality Max:")
	maxText, avgText, found := strings.Cut(rest, "average:")
	if !found {
		c.err = fmt.Errorf("checkMesh line %q: expected \"Mesh non-orthogonality Max: X average: Y\"", raw)
		return
	}
	maxVal, errMax := strconv.ParseFloat(strings.TrimSpace(maxText), 64)
	avgVal, errAvg := strconv.ParseFloat(strings.TrimSpace(avgText), 64)
	if errMax != nil || errAvg != nil {
		c.err = fmt.Errorf("checkMesh line %q: expected finite numbers for max and average non-orthogonality", raw)
		return
	}
	c.report.MaxNonOrthogonalityDeg = maxVal
	c.report.MeanNonOrthogonalityDeg = avgVal
}

func (c *meshCheck) readSevereFaces(raw, trimmed string) {
	_, after, found := strings.Cut(trimmed, "faces:")
	if !found {
		c.err = fmt.Errorf("checkMesh line %q: expected \"faces: N\"", raw)
		return
	}
	count, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(after), "."))
	if err != nil {
		c.err = fmt.Errorf("checkMesh line %q: expected a whole number of severely non-orthogonal faces", raw)
		return
	}
	c.report.SevereFaces = count
}

func (c *meshCheck) readSkewness(raw, trimmed string) {
	fields := strings.Fields(strings.TrimPrefix(trimmed, "Max skewness ="))
	if len(fields) == 0 {
		c.err = fmt.Errorf("checkMesh line %q: expected a number after \"Max skewness =\"", raw)
		return
	}
	token := strings.TrimRight(fields[0], ",.")
	value, err := strconv.ParseFloat(token, 64)
	if err != nil {
		c.err = fmt.Errorf("checkMesh line %q: expected a skewness number", raw)
		return
	}
	c.report.MaxSkewness = value
}
