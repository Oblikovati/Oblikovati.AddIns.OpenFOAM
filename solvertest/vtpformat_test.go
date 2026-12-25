// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
)

// rawVTP has the arrays of a file before flow/vtp reads them.
type rawVTP struct {
	HeaderType string     `xml:"header_type,attr"`
	Lines      []rawArray `xml:"PolyData>Piece>Lines>DataArray"`
	Polys      []rawArray `xml:"PolyData>Piece>Polys>DataArray"`
}

type rawArray struct {
	Name   string `xml:"Name,attr"`
	Type   string `xml:"type,attr"`
	Format string `xml:"format,attr"`
	Text   string `xml:",chardata"`
}

// byteCount gives the number of bytes that the header of a binary array names, and
// the number of bytes that follow it.
func (a rawArray) byteCount(t *testing.T, headerType string) (named, present uint64) {
	t.Helper()
	size := map[string]int{"UInt32": 4, "UInt64": 8}[headerType]
	raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(a.Text), ""))
	if err != nil || a.Format != "binary" || size == 0 || len(raw) < size {
		t.Fatalf("array %s has the format %q, the header type %q, and %d bytes (%v), want an inline binary array", a.Name, a.Format, headerType, len(raw), err)
	}
	header := make([]byte, 8)
	copy(header, raw[:size])
	return binary.LittleEndian.Uint64(header), uint64(len(raw) - size)
}

// TestByteCountOfBinaryConnectivity tells if this version needs the rule
// overstatedByWriter of flow/vtp. When no version of the window needs it, delete it.
func TestByteCountOfBinaryConnectivity(t *testing.T) {
	run := usualPipe(t, defaultCells)
	ctx, cancel := testContext(t)
	defer cancel()
	samples, err := run.engine.TakeSamples(ctx, run.study, casegen.SampleRequest{Fields: []string{"p", "U"},
		Planes:      []casegen.PlaneSample{{Name: "binary", Origin: domain.Point{0.050, 0, 0}, Normal: domain.Point{1, 0, 0}}},
		Streamlines: []casegen.StreamlineSample{{Name: "binary_lines", FromPatch: run.study.Openings[0].Patch, Count: 5}}})
	if err != nil {
		t.Fatal(err)
	}
	needed := false
	for _, name := range []string{samples.Files["binary"], samples.Files["binary_lines"]} {
		needed = checkByteCounts(t, filepath.Join(run.folder, filepath.FromSlash(name))) || needed
	}
	t.Logf("OpenFOAM %d: is the rule overstatedByWriter necessary: %t", testBench.runtime.Version().API, needed)
}

// isOverstated fails for a wrong number of bytes that the rule does not correct.
func (a rawArray) isOverstated(t *testing.T, headerType string) bool {
	t.Helper()
	named, present := a.byteCount(t, headerType)
	t.Logf("%s of %s: the header names %d bytes, and %d follow", a.Name, a.Type, named, present)
	if named == present {
		return false
	}
	if valueBytes := map[string]uint64{"Int32": 4, "Int64": 8}[a.Type]; a.Name != "connectivity" || named != present*valueBytes {
		t.Errorf("the array %s of %s has a different defect than the one of v2512", a.Name, a.Type)
	}
	return true
}

// checkByteCounts is true for a file whose connectivity needs the rule.
func checkByteCounts(t *testing.T, path string) bool {
	t.Helper()
	var file rawVTP
	if err := xml.Unmarshal([]byte(readText(t, path)), &file); err != nil {
		t.Fatal(err)
	}
	needed, connectivities := false, 0
	for _, a := range append(file.Lines, file.Polys...) {
		if a.Name == "connectivity" {
			connectivities++
		}
		needed = a.isOverstated(t, file.HeaderType) || needed
	}
	if connectivities != 1 {
		t.Errorf("%s has %d connectivity arrays, want 1", path, connectivities)
	}
	return needed
}
