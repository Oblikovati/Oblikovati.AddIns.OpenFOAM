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

// TestByteCountOfBinaryConnectivity fails when the header of a binary array of a
// section or of a streamline file names a wrong number of bytes. flow/vtp refuses
// such a file. OpenFOAM v2512 wrote such headers for connectivity.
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
	for _, name := range []string{samples.Files["binary"], samples.Files["binary_lines"]} {
		checkByteCounts(t, filepath.Join(run.folder, filepath.FromSlash(name)))
	}
}

// check fails for a header that names a wrong number of bytes.
func (a rawArray) check(t *testing.T, headerType string) {
	t.Helper()
	named, present := a.byteCount(t, headerType)
	t.Logf("%s of %s: the header names %d bytes, and %d follow", a.Name, a.Type, named, present)
	if named != present {
		t.Errorf("the array %s of %s has a header that names %d bytes, want the %d bytes that follow", a.Name, a.Type, named, present)
	}
}

// checkByteCounts checks the cell arrays of a file, which must have one connectivity.
func checkByteCounts(t *testing.T, path string) {
	t.Helper()
	var file rawVTP
	if err := xml.Unmarshal([]byte(readText(t, path)), &file); err != nil {
		t.Fatal(err)
	}
	connectivities := 0
	for _, a := range append(file.Lines, file.Polys...) {
		if a.Name == "connectivity" {
			connectivities++
		}
		a.check(t, file.HeaderType)
	}
	if connectivities != 1 {
		t.Errorf("%s has %d connectivity arrays, want 1", path, connectivities)
	}
}
