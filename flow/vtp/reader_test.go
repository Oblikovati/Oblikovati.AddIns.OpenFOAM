// SPDX-License-Identifier: GPL-3.0-or-later

package vtp_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"math"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/vtp"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func read(t *testing.T, text string) vtp.PolyData {
	t.Helper()
	poly, err := vtp.Read(strings.NewReader(text))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return poly
}

func areaMean(t *testing.T, poly vtp.PolyData, name string) float64 {
	t.Helper()
	mean, err := poly.AreaMean(name)
	if err != nil {
		t.Fatalf("AreaMean: %v", err)
	}
	return mean
}

func TestReadSquare(t *testing.T) {
	poly := read(t, fixture(t, "plane.vtp"))
	if len(poly.Points) != 4 || len(poly.Triangles) != 2 {
		t.Fatalf("got %d points, %d triangles", len(poly.Points), len(poly.Triangles))
	}
	if mean := areaMean(t, poly, "p"); math.Abs(mean-0.5) > 1e-12 {
		t.Errorf("AreaMean(p) = %v, want 0.5", mean)
	}
}

// onePiece makes an ASCII file with one Piece; counts are the Piece attributes.
func onePiece(counts, body string) string {
	return "<VTKFile type='PolyData'><PolyData><Piece " + counts + ">" + body +
		"</Piece></PolyData></VTKFile>"
}

func array(name, components, values string) string {
	return "<DataArray type='Float32' Name='" + name + "' NumberOfComponents='" + components +
		"' format='ascii'>" + values + "</DataArray>"
}

func points(values string) string {
	return "<Points>" + array("Points", "3", values) + "</Points>"
}

func cells(element, offsets, connectivity string) string {
	return "<" + element + ">" + array("connectivity", "1", connectivity) +
		array("offsets", "1", offsets) + "</" + element + ">"
}

const squarePoints = "0 0 0 1 0 0 1 1 0 0 1 0"

func TestReadPolygonsAsTriangles(t *testing.T) {
	poly := read(t, onePiece("NumberOfPoints='4' NumberOfPolys='1'",
		points(squarePoints)+cells("Polys", "4", "0 1 2 3")+
			"<CellData>"+array("p", "1", "7")+"</CellData>"))
	want := [][3]int{{0, 1, 2}, {0, 2, 3}}
	if !reflect.DeepEqual(poly.Triangles, want) {
		t.Fatalf("triangles = %v, want %v", poly.Triangles, want)
	}
	field, err := poly.Field("p")
	if err != nil || !field.OnCells || !reflect.DeepEqual(field.Values, []float64{7, 7}) {
		t.Errorf("field = %+v, %v; want the cell value on each triangle", field, err)
	}
}

func TestAreaMeanWeightsCellValuesByArea(t *testing.T) {
	poly := read(t, onePiece("NumberOfPoints='5' NumberOfPolys='2'",
		points("0 0 0 1 0 0 0 1 0 3 0 0 0 0 0")+cells("Polys", "3 6", "0 1 2 4 3 2")+
			"<CellData>"+array("p", "1", "2 6")+"</CellData>"))
	if mean := areaMean(t, poly, "p"); math.Abs(mean-5) > 1e-12 {
		t.Errorf("AreaMean(p) = %v, want (0.5*2+1.5*6)/2 = 5", mean)
	}
}

func TestReadLines(t *testing.T) {
	poly := read(t, fixture(t, "tracks.vtp"))
	if !reflect.DeepEqual(poly.Lines, [][]int{{0, 1, 2}}) || len(poly.Triangles) != 0 {
		t.Fatalf("lines = %v, triangles = %v", poly.Lines, poly.Triangles)
	}
	if length := poly.LineLength(); math.Abs(length-2) > 1e-12 {
		t.Errorf("LineLength = %v, want 2", length)
	}
}

func TestReadMorePiecesWithShiftedIndices(t *testing.T) {
	text := fixture(t, "tracks.vtp")
	start := strings.Index(text, "<Piece")
	end := strings.Index(text, "</Piece>") + len("</Piece>")
	poly := read(t, text[:end]+text[start:end]+text[end:])
	if !reflect.DeepEqual(poly.Lines, [][]int{{0, 1, 2}, {3, 4, 5}}) || len(poly.Points) != 6 {
		t.Fatalf("lines = %v with %d points", poly.Lines, len(poly.Points))
	}
	field, err := poly.Field("p")
	if err != nil || !reflect.DeepEqual(field.Values, []float64{3, 2, 1, 3, 2, 1}) {
		t.Errorf("field = %+v, %v", field, err)
	}
	if length := poly.LineLength(); math.Abs(length-4) > 1e-12 {
		t.Errorf("LineLength = %v, want 4", length)
	}
}

func assertError(t *testing.T, text string, fragments ...string) {
	t.Helper()
	poly, err := vtp.Read(strings.NewReader(text))
	if err == nil {
		t.Fatalf("Read accepted %q", text)
	}
	if !reflect.DeepEqual(poly, vtp.PolyData{}) {
		t.Errorf("Read gave partial data with %v", err)
	}
	for _, fragment := range fragments {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("error %q does not contain %q", err, fragment)
		}
	}
}

func TestTruncatedFileIsAnError(t *testing.T) {
	for _, name := range []string{"plane.vtp", "tracks.vtp"} {
		text := fixture(t, name)
		assertError(t, text[:len(text)/2], "vtp:")
		for cut := range strings.LastIndex(text, ">") + 1 {
			assertError(t, text[:cut])
		}
	}
}

func TestInvalidContentIsAnError(t *testing.T) {
	good := fixture(t, "plane.vtp")
	lines := fixture(t, "tracks.vtp")
	cases := []struct{ name, text, old, new, want string }{
		{"short values", good, "\n0 1 1 0", "\n0 1 1", "p has 3 values"},
		{"point count", good, "NumberOfPoints='4'", "NumberOfPoints='5'", "expected 5 tuples"},
		{"no point count", good, "NumberOfPoints='4'", "", "NumberOfPoints"},
		{"polygon count", good, "NumberOfPolys='2'", "NumberOfPolys='3'", "offsets"},
		{"index", good, "0 2 3", "0 2 4", "index 4"},
		{"fraction index", good, "0 2 3", "0 2 2.5", "2.5"},
		{"offsets order", good, "3 6", "7 6", "offset 7"},
		{"long connectivity", good, "0 2 3", "0 2 3 1", "connectivity"},
		{"two corners", good, "3 6", "2 6", "at least 3"},
		{"coordinate", good, "1 1 0\n", "1 NaN 0\n", "NaN"},
		{"number", good, "\n0 1 1 0", "\n0 1 x 0", `"x"`},
		{"compressor", good, "version='0.1'", "compressor='vtkZLibDataCompressor'", "vtkZLibDataCompressor"},
		{"file type", good, "type='PolyData'", "type='UnstructuredGrid'", "UnstructuredGrid"},
		{"format", good, "format='ascii'>\n0 1 1 0", "format='hex'>\n0 1 1 0", "hex"},
		{"cell data on lines", lines, "<PointData>", "<CellData>" + array("c", "1", "1") + "</CellData><PointData>", "cell data"},
		{"strips", lines, "NumberOfLines='1'", "NumberOfLines='1' NumberOfStrips='1'", "strips"},
		{"same name", good, "Name='U'", "Name='p'", "two times"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertError(t, strings.Replace(c.text, c.old, c.new, 1), c.want)
		})
	}
}

// A count of 0, or no count, must not drop the values of its element.
func TestValuesWithoutACountAreAnError(t *testing.T) {
	plane, tracks := fixture(t, "plane.vtp"), fixture(t, "tracks.vtp")
	counted := func(element string) string {
		return onePiece("NumberOfPoints='3'", points("0 0 0 1 0 0 2 0 0")+cells(element, "3", "0 1 2"))
	}
	cases := []struct{ name, text, attribute, values string }{
		{"points", onePiece("NumberOfPoints='0'", points("0 0 0")), "NumberOfPoints", "3 values"},
		{"no polygon count", strings.Replace(plane, "NumberOfPolys='2'", "", 1), "NumberOfPolys", "2 values"},
		{"polygon count 0", strings.Replace(plane, "NumberOfPolys='2'", "NumberOfPolys='0'", 1), "NumberOfPolys", "2 values"},
		{"no line count", strings.Replace(tracks, "NumberOfLines='1'", "", 1), "NumberOfLines", "1 values"},
		{"line count 0", strings.Replace(tracks, "NumberOfLines='1'", "NumberOfLines='0'", 1), "NumberOfLines", "1 values"},
		{"vertices", counted("Verts"), "NumberOfVerts", "3 values"},
		{"strips", counted("Strips"), "NumberOfStrips", "3 values"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertError(t, c.text, c.attribute, c.values)
		})
	}
}

// emptyPiece has no point and no cell, with arrays of no value in each format.
func emptyPiece(format, content string) string {
	array := "<DataArray type='Float32' Name='Points' NumberOfComponents='3' format='" +
		format + "'>" + content + "</DataArray>"
	lines := strings.ReplaceAll(array, "Name='Points' NumberOfComponents='3'", "Name='offsets'")
	return onePiece("NumberOfPoints='0' NumberOfLines='0'",
		"<Points>"+array+"</Points><Lines>"+lines+"</Lines>")
}

func TestEmptyPieceIsRead(t *testing.T) {
	zeroBytes := base64.StdEncoding.EncodeToString(make([]byte, 4))
	for _, text := range []string{emptyPiece("ascii", "\n"), emptyPiece("binary", zeroBytes), emptyPiece("binary", "\n")} {
		if poly := read(t, text); len(poly.Points) != 0 || len(poly.Lines) != 0 {
			t.Errorf("got %+v from %q", poly, text)
		}
	}
}

func TestBadCountNamesTheAttribute(t *testing.T) {
	text := fixture(t, "plane.vtp")
	for _, attribute := range []string{"NumberOfPoints", "NumberOfPolys"} {
		bad := strings.Replace(text, attribute+"='", attribute+"='-", 1)
		assertError(t, bad, attribute)
	}
}

func TestPiecesWithOtherFieldsAreAnError(t *testing.T) {
	text := fixture(t, "tracks.vtp")
	start := strings.Index(text, "<Piece")
	end := strings.Index(text, "</Piece>") + len("</Piece>")
	other := strings.Replace(text[start:end], "Name='p'", "Name='q'", 1)
	assertError(t, text[:end]+other+text[end:], `"q"`)
	assertError(t, "<VTKFile type='PolyData'><PolyData/></VTKFile>", "Piece")
}

func TestNonFiniteFieldValuesAreKept(t *testing.T) {
	text := strings.Replace(fixture(t, "plane.vtp"), "\n0 1 1 0\n", "\n-nan inf 1 0\n", 1)
	poly := read(t, text)
	field, err := poly.Field("p")
	if err != nil || !math.IsNaN(field.Values[0]) || !math.IsInf(field.Values[1], 1) {
		t.Fatalf("field = %+v, %v", field, err)
	}
	if mean := areaMean(t, poly, "p"); !math.IsNaN(mean) {
		t.Errorf("AreaMean = %v, want NaN", mean)
	}
}

func TestUnknownFieldNamesThePresentOnes(t *testing.T) {
	poly := read(t, fixture(t, "plane.vtp"))
	_, err := poly.AreaMean("T")
	if err == nil || !strings.Contains(err.Error(), `"T"`) || !strings.Contains(err.Error(), "p, U") {
		t.Errorf("error = %v, want the name T and the present fields p, U", err)
	}
}

func TestAreaMeanRefusesVectorsAndNoArea(t *testing.T) {
	if _, err := read(t, fixture(t, "plane.vtp")).AreaMean("U"); err == nil {
		t.Error("AreaMean accepted a vector field")
	}
	if _, err := read(t, fixture(t, "tracks.vtp")).AreaMean("p"); err == nil {
		t.Error("AreaMean accepted a file with no triangle")
	}
}

// encoding describes one binary variant of the VTK XML format.
type encoding struct {
	headerType string
	order      binary.AppendByteOrder
	orderName  string
	appended   bool
}

func (e encoding) block(values []float32) string {
	raw := []byte{}
	if e.headerType == "UInt64" {
		raw = e.order.AppendUint64(raw, uint64(4*len(values)))
	} else {
		raw = e.order.AppendUint32(raw, uint32(4*len(values)))
	}
	for _, v := range values {
		raw = e.order.AppendUint32(raw, math.Float32bits(v))
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// file writes a square in one quad with a point field p and a cell field c.
func (e encoding) file() string {
	tail := &bytes.Buffer{}
	data := func(name, components string, values ...float32) string {
		head := "<DataArray type='Float32' Name='" + name + "' NumberOfComponents='" + components
		if !e.appended {
			return head + "' format='binary'>\n  " + e.block(values) + "\n</DataArray>"
		}
		offset := tail.Len()
		tail.WriteString(e.block(values))
		return head + "' format='appended' offset='" + strconv.Itoa(offset) + "'/>"
	}
	body := "<Points>" + data("Points", "3", 0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0) + "</Points>" +
		"<Polys>" + data("connectivity", "1", 0, 1, 2, 3) + data("offsets", "1", 4) + "</Polys>" +
		"<PointData>" + data("p", "1", 0, 1, 1, 0) + "</PointData>" +
		"<CellData>" + data("c", "1", 0.25) + "</CellData>"
	text := "<VTKFile type='PolyData' byte_order='" + e.orderName + "' header_type='" + e.headerType +
		"'><PolyData><Piece NumberOfPoints='4' NumberOfPolys='1'>" + body + "</Piece></PolyData>"
	if e.appended {
		text += "<AppendedData encoding='base64'>\n _" + tail.String() + "\n</AppendedData>"
	}
	return text + "</VTKFile>"
}

func binaryVariants() []encoding {
	return []encoding{
		{"UInt64", binary.LittleEndian, "LittleEndian", false},
		{"UInt32", binary.BigEndian, "BigEndian", false},
		{"UInt64", binary.LittleEndian, "LittleEndian", true},
		{"UInt32", binary.LittleEndian, "LittleEndian", true},
	}
}

func TestBinaryAndASCIIAreEqual(t *testing.T) {
	ascii := read(t, onePiece("NumberOfPoints='4' NumberOfPolys='1'",
		points(squarePoints)+cells("Polys", "4", "0 1 2 3")+
			"<PointData>"+array("p", "1", "0 1 1 0")+"</PointData>"+
			"<CellData>"+array("c", "1", "0.25")+"</CellData>"))
	for _, variant := range binaryVariants() {
		if got := read(t, variant.file()); !reflect.DeepEqual(got, ascii) {
			t.Errorf("%+v: got %+v, want %+v", variant, got, ascii)
		}
	}
}

func TestDamagedBinaryIsAnError(t *testing.T) {
	inline, appended := binaryVariants()[0], binaryVariants()[2]
	first := inline.block([]float32{0, 1, 1, 0})
	cases := []struct{ name, text, old, new, want string }{
		{"cut block", inline.file(), first, first[:len(first)-4], "bytes"},
		{"cut header", inline.file(), first, first[:4], "header"},
		{"extra bytes", inline.file(), first, first + "AAAA", "bytes"},
		{"not base64", inline.file(), first, "****" + first[4:], "base64"},
		{"header type", inline.file(), "header_type='UInt64'", "header_type='Int8'", "Int8"},
		{"byte order", inline.file(), "byte_order='LittleEndian'", "byte_order='Middle'", "Middle"},
		{"value type", inline.file(), "type='Float32' Name='p'", "type='Float16' Name='p'", "Float16"},
		{"offset", appended.file(), "offset='0'", "offset='99999'", "99999"},
		{"raw appended", appended.file(), "encoding='base64'", "encoding='raw'", "raw"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertError(t, strings.Replace(c.text, c.old, c.new, 1), c.want)
		})
	}
}

// overstated makes an inline array whose header gives factor times the true
// byte count.
func overstated(name string, factor int, values ...uint32) string {
	raw := binary.LittleEndian.AppendUint32(nil, uint32(4*factor*len(values)))
	for _, v := range values {
		raw = binary.LittleEndian.AppendUint32(raw, v)
	}
	return "<DataArray type='Int32' Name='" + name + "' format='binary'>" +
		base64.StdEncoding.EncodeToString(raw) + "</DataArray>"
}

// OpenFOAM v2512 writes the connectivity header as the byte count times 4.
func TestOverstatedConnectivityHeaderOfOpenFOAM(t *testing.T) {
	file := func(connectivity, offsets string) string {
		return onePiece("NumberOfPoints='3' NumberOfLines='1'",
			points("0 0 0 1 0 0 2 0 0")+"<Lines>"+connectivity+offsets+"</Lines>")
	}
	offsets := array("offsets", "1", "3")
	poly := read(t, file(overstated("connectivity", 4, 0, 1, 2), offsets))
	if !reflect.DeepEqual(poly.Lines, [][]int{{0, 1, 2}}) {
		t.Errorf("lines = %v", poly.Lines)
	}
	assertError(t, file(overstated("connectivity", 4, 0, 1), offsets), "2 values")
	assertError(t, file(overstated("connectivity", 3, 0, 1, 2), offsets), "bytes")
	assertError(t, file(array("connectivity", "1", "0 1 2"), overstated("offsets", 4, 3)), "bytes")
}

func TestIntegerArraysInBinary(t *testing.T) {
	for _, kind := range []struct {
		name string
		size int
	}{{"Int8", 1}, {"UInt8", 1}, {"Int16", 2}, {"UInt16", 2}, {"Int32", 4}, {"UInt32", 4}, {"Int64", 8}, {"UInt64", 8}, {"Float64", 8}} {
		raw := binary.LittleEndian.AppendUint32(nil, uint32(3*kind.size))
		for _, v := range []uint64{0, 1, 2} {
			if kind.name == "Float64" {
				v = math.Float64bits(float64(v))
			}
			raw = append(raw, binary.LittleEndian.AppendUint64(nil, v)[:kind.size]...)
		}
		connectivity := "<DataArray type='" + kind.name + "' Name='connectivity' format='binary'>" +
			base64.StdEncoding.EncodeToString(raw) + "</DataArray>"
		poly := read(t, onePiece("NumberOfPoints='3' NumberOfLines='1'",
			points("0 0 0 1 0 0 2 0 0")+"<Lines>"+connectivity+array("offsets", "1", "3")+"</Lines>"))
		if !reflect.DeepEqual(poly.Lines, [][]int{{0, 1, 2}}) {
			t.Errorf("%s: lines = %v", kind.name, poly.Lines)
		}
	}
}
