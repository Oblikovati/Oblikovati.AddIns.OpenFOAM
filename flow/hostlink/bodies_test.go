// SPDX-License-Identifier: GPL-3.0-or-later

package hostlink_test

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/study"
)

const boreDiameterM, outerDiameterM, lengthM = 0.010, 0.014, 0.100

// pipeWithAxes has the axis of the CAD kernel on the bore and on the outer face.
func pipeWithAxes() domain.Snapshot {
	snap := flowtest.PipeSnapshot(boreDiameterM, outerDiameterM, lengthM, 64)
	snap.Faces[0].Axis = &domain.Axis{Origin: domain.Point{0.02, 0, 0}, Direction: domain.Point{1, 0, 0}}
	snap.Faces[1].Axis = &domain.Axis{Direction: domain.Point{-1, 0, 0}}
	return snap
}

func pipeDesk() (*hosttest.Desk, domain.Snapshot) {
	desk, snap := hosttest.NewDesk(), pipeWithAxes()
	desk.AddPart("Pipe", snap)
	return desk, snap
}

func onlyBody(t *testing.T, l hostlink.Link) hostlink.Body {
	t.Helper()
	bodies, err := l.SolidBodies()
	if err != nil || len(bodies) != 1 {
		t.Fatalf("got the bodies %v and the error %v, want 1 body", bodies, err)
	}
	return bodies[0]
}

func readPipe(t *testing.T, host client.Caller) domain.Snapshot {
	t.Helper()
	l := hostlink.New(host)
	snap, err := l.ReadFacets(onlyBody(t, l), 0.01)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func isNear(got, want float64) bool { return math.Abs(got-want) <= 1e-12*math.Abs(want) }

func TestReadFacetsGivesEachFaceItsTriangles(t *testing.T) {
	desk, want := pipeDesk()
	got := readPipe(t, desk)
	if got.BodyKey != want.BodyKey || len(got.Faces) != len(want.Faces) {
		t.Fatalf("got the body %q with %d faces, want %q with %d", got.BodyKey, len(got.Faces), want.BodyKey, len(want.Faces))
	}
	for i, f := range got.Faces {
		if f.Key != want.Faces[i].Key || !isNear(domain.Area(f), domain.Area(want.Faces[i])) {
			t.Errorf("got the face %q with %g m², want %q with %g m²", f.Key, domain.Area(f), want.Faces[i].Key, domain.Area(want.Faces[i]))
		}
	}
	// The two rings of the bore have 64 corners each, and the seam is there one time.
	if bore := got.Faces[0]; len(bore.Vertices) != 128 || len(bore.Triangles) != 128 {
		t.Errorf("got %d vertices and %d triangles, want 128 of each after the weld", len(bore.Vertices), len(bore.Triangles))
	}
	if facets := slices.DeleteFunc(desk.Calls(), func(m string) bool { return m != wire.MethodBodyCalculateFacets }); len(facets) != 1 {
		t.Errorf("got %d calls for facets, want 1", len(facets))
	}
}

func TestReadFacetsGivesTheAxesInMetres(t *testing.T) {
	desk, want := pipeDesk()
	got := readPipe(t, desk)
	if axis := got.Faces[0].Axis; axis == nil || !isNear(axis.Origin[0], 0.02) {
		t.Errorf("got the axis %v, want the origin at 0.02 m", axis)
	}
	if axis := got.Faces[1].Axis; axis == nil || *axis != *want.Faces[1].Axis {
		t.Errorf("got the axis %v, want %v", axis, want.Faces[1].Axis)
	}
	if got.Faces[2].Axis != nil || got.Faces[3].Axis != nil {
		t.Error("got an axis for a flat face, want none")
	}
}

// A lost axis would change the check of a moving wall, so it is never left out in silence.
func TestReadFacetsNamesTheFaceWithoutGeometry(t *testing.T) {
	desk, _ := pipeDesk()
	body := onlyBody(t, hostlink.New(desk))
	refused := cannedHost{desk, map[string]string{wire.MethodBodyFaceGeometry: `{"surface":{"kind":"cylinder","origin":[0,0,0]}}`}}
	desk.FailNext(wire.MethodBodyFaceGeometry, "the kernel has no answer")
	for text, host := range map[string]client.Caller{"the kernel has no answer": desk, "3 numbers": refused} {
		_, err := hostlink.New(host).ReadFacets(body, 0.01)
		for _, part := range []string{text, `"bore"`, `"Solid1"`} {
			if err == nil || !strings.Contains(err.Error(), part) {
				t.Errorf("got the error %v, want the text %s", err, part)
			}
		}
	}
}

func TestGeometryIndexSkipsSurfaceBodies(t *testing.T) {
	desk := hosttest.NewDesk()
	part := desk.AddPart("Pipe", pipeWithAxes())
	desk.AddSurfaceBody(part, domain.Snapshot{BodyKey: "sheet", Faces: flowtest.FluidCylinder(0.01, 0.1, 8).Faces[:1]})
	l := hostlink.New(desk)
	body := onlyBody(t, l)
	if body.Key != "pipe" || body.Index != 1 || body.GeometryIndex != 0 {
		t.Fatalf("got %+v, want the pipe with the index 1 and the geometry index 0", body)
	}
	snap, err := l.ReadFacets(body, 0.01)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Faces) != 4 || snap.Faces[0].Axis == nil {
		t.Errorf("got %+v, want the 4 faces of the pipe with an axis on the bore", snap.Faces)
	}
}

// cannedHost answers some methods with a fixed text.
type cannedHost struct {
	client.Caller
	replies map[string]string
}

func (h cannedHost) Call(method string, req []byte) ([]byte, error) {
	if reply, canned := h.replies[method]; canned {
		return []byte(reply), nil
	}
	return h.Caller.Call(method, req)
}

func TestReadFacetsRefusesAReplyThatDoesNotFit(t *testing.T) {
	desk, _ := pipeDesk()
	body := onlyBody(t, hostlink.New(desk))
	body.FaceKeys = []string{"a", "b"}
	const corners = `"vertexCoordinates":[0,0,0, 1,0,0, 0,1,0]`
	for reply, want := range map[string]string{
		`{` + corners + `,"vertexIndices":[0,1,2],"indexCountPerFace":[3]}`:                 "1 counts for 2 faces",
		`{` + corners + `,"vertexIndices":[0,1,2],"indexCountPerFace":[3,3]}`:               `face "b"`,
		`{` + corners + `,"vertexIndices":[0,1,2],"indexCountPerFace":[2,1]}`:               `face "a"`,
		`{` + corners + `,"vertexIndices":[0,1,2,0,1,2],"indexCountPerFace":[3,0]}`:         "3 vertex indices",
		`{` + corners + `,"vertexIndices":[0,1,3,0,1,2],"indexCountPerFace":[3,3]}`:         "vertex index 3",
		`{` + corners + `,"vertexIndices":[0,-1,2,0,1,2],"indexCountPerFace":[3,3]}`:        "vertex index -1",
		`{"vertexCoordinates":[0,0,0,1],"vertexIndices":[0,0,0],"indexCountPerFace":[3,0]}`: "4 coordinates",
		`{` + corners + `,"vertexIndices":[0,1,2,0,1,2],"indexCountPerFace":[-3,9]}`:        `face "a"`,
	} {
		host := cannedHost{desk, map[string]string{wire.MethodBodyCalculateFacets: reply}}
		if _, err := hostlink.New(host).ReadFacets(body, 0.01); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got the error %v, want the text %q", reply, err, want)
		}
	}
}

// shuffledHost gives the same triangles as the desk, but in a different order and with
// different numbers of the vertices.
type shuffledHost struct {
	client.Caller
	random *rand.Rand
}

func (h shuffledHost) Call(method string, req []byte) ([]byte, error) {
	reply, err := h.Caller.Call(method, req)
	if err != nil || method != wire.MethodBodyCalculateFacets {
		return reply, err
	}
	var set wire.FacetSetResult
	if err := json.Unmarshal(reply, &set); err != nil {
		return nil, err
	}
	first := 0
	for _, count := range set.IndexCountPerFace {
		h.shuffleTriangles(set.VertexIndices[first : first+count])
		first += count
	}
	return json.Marshal(h.renumbered(set))
}

func (h shuffledHost) shuffleTriangles(indices []int) {
	h.random.Shuffle(len(indices)/3, func(i, j int) {
		for corner := range 3 {
			indices[3*i+corner], indices[3*j+corner] = indices[3*j+corner], indices[3*i+corner]
		}
	})
	for i := 0; i < len(indices); i += 3 {
		for range h.random.IntN(3) {
			copy(indices[i:], []int{indices[i+1], indices[i+2], indices[i]})
		}
	}
}

func (h shuffledHost) renumbered(set wire.FacetSetResult) wire.FacetSetResult {
	places := h.random.Perm(set.VertexCount)
	coordinates := make([]float64, len(set.VertexCoordinates))
	for from, to := range places {
		copy(coordinates[3*to:], set.VertexCoordinates[3*from:3*from+3])
	}
	for i, vertex := range set.VertexIndices {
		set.VertexIndices[i] = places[vertex]
	}
	set.VertexCoordinates = coordinates
	return set
}

func TestReadForStudyIsRepeatable(t *testing.T) {
	desk, snap := pipeDesk()
	s := flowtest.PipeStudy(snap)
	prints := map[string]bool{}
	for seed := range uint64(5) {
		read, err := hostlink.New(shuffledHost{desk, rand.New(rand.NewPCG(seed, 1))}).ReadForStudy(s, "pipe")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := domain.Assemble(s, read); err != nil {
			t.Error(err)
		}
		prints[read.Fingerprint()] = true
	}
	if len(prints) != 1 {
		t.Errorf("got %d fingerprints for one part and one study, want 1", len(prints))
	}
}

// The live host needs a frame of its window for each call, which is 20 s for a part with 300
// faces. Only the direction of a moving wall needs the axis of its face.
func TestOnlyAMovingWallNeedsItsAxis(t *testing.T) {
	desk, snap := pipeDesk()
	link, s := hostlink.New(desk), flowtest.PipeStudy(snap)
	for moving, want := range map[bool]int{false: 0, true: 1} {
		read := s
		if moving {
			read = withMovingBore(s)
		}
		from := len(desk.Calls())
		got, err := link.ReadForStudy(read, "pipe")
		if err != nil {
			t.Fatal(err)
		}
		calls := slices.DeleteFunc(desk.Calls()[from:], func(method string) bool { return method != wire.MethodBodyFaceGeometry })
		if len(calls) != want {
			t.Errorf("a wall moves: %v: got %d calls for the geometry of a face, want %d", moving, len(calls), want)
		}
		if axis := got.Faces[0].Axis; moving && (axis == nil || !isNear(axis.Origin[0], 0.02)) {
			t.Errorf("got the axis %v of the wall that moves, want one from 0.02 m", axis)
		}
	}
}

// withMovingBore shares no conditions with the study.
func withMovingBore(s study.Study) study.Study {
	i := slices.IndexFunc(s.Faces, func(f study.PatchBinding) bool { return f.FaceKey == "bore" })
	s.Conditions = append(slices.Clone(s.Conditions), study.Condition{
		ID: "moving", Kind: study.ConditionMovingWall, Patch: s.Faces[i].Patch, Value: study.Quantity{Value: 1, Unit: "mm/s"}, Direction: [3]float64{1, 0, 0},
	})
	return s
}

// The check after each change of a part compares the fingerprint of a run with this one.
func TestReadShapeHasTheSameFingerprint(t *testing.T) {
	desk, snap := pipeDesk()
	link, s := hostlink.New(desk), flowtest.PipeStudy(snap)
	complete, err := link.ReadForStudy(s, "pipe")
	if err != nil {
		t.Fatal(err)
	}
	solids, err := link.SolidBodies()
	if err != nil {
		t.Fatal(err)
	}
	from := len(desk.Calls())
	shape, err := link.ReadShape(s, solids[0])
	if err != nil || shape.Fingerprint() != complete.Fingerprint() {
		t.Errorf("got the fingerprint %q and the error %v, want %q", shape.Fingerprint(), err, complete.Fingerprint())
	}
	if calls := desk.Calls()[from:]; slices.Contains(calls, wire.MethodBodyFaceGeometry) {
		t.Errorf("got the calls %q, want none for one face", calls)
	}
	desk.FailNext(wire.MethodBodyRangeBox, "no answer")
	if _, err := link.ReadShape(s, solids[0]); err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Errorf("got the error %v, want the text of the host", err)
	}
}

func TestReadFaceAxes(t *testing.T) {
	desk, _ := pipeDesk()
	link := hostlink.New(desk)
	if axes, err := link.ReadFaceAxes("pipe", nil); err != nil || len(axes) != 0 {
		t.Fatalf("empty keys: got %v, %v", axes, err)
	}
	axes, err := link.ReadFaceAxes("pipe", []string{"bore", "end-0", "missing", "bore"})
	if err != nil {
		t.Fatal(err)
	}
	if len(axes) != 1 {
		t.Fatalf("got %d axes %+v, want only bore", len(axes), axes)
	}
	if ax := axes["bore"]; !isNear(ax.Origin[0], 0.02) || ax.Direction != (domain.Point{1, 0, 0}) {
		t.Errorf("got bore axis %+v, want origin X=0.02 m along +X", ax)
	}
}

// toleranceLog keeps the tolerance of each request for facets, in centimetres.
type toleranceLog struct {
	client.Caller
	tolerances []float64
}

func (h *toleranceLog) Call(method string, req []byte) ([]byte, error) {
	if method == wire.MethodBodyCalculateFacets {
		var args wire.CalculateFacetsArgs
		if err := json.Unmarshal(req, &args); err != nil {
			return nil, err
		}
		h.tolerances = append(h.tolerances, args.Tolerance)
	}
	return h.Caller.Call(method, req)
}

func TestToleranceFollowsTheSmallestOpening(t *testing.T) {
	desk, snap := pipeDesk()
	lid, err := domain.LidForLoop(snap.Faces[2], 1)
	if err != nil {
		t.Fatal(err)
	}
	diagonalCM := 100 * math.Sqrt(lengthM*lengthM+2*outerDiameterM*outerDiameterM)
	first, final := 0.0005*diagonalCM, 0.0005*100*domain.HydraulicDiameter(lid)

	complete := flowtest.PipeStudy(snap)
	mixed := flowtest.PipeStudy(snap)
	mixed.AddOpening("outer", 0) // no hole, but larger than the bore
	mixed.AddOpening("lost", 1)
	mixed.AddOpening("end-0", 7)
	for name, c := range map[string]struct {
		s    study.Study
		want []float64
	}{
		"two equal lids": {complete, []float64{first, final}},
		"mixed":          {mixed, []float64{first, final}},
		"no opening":     {study.New("S1", "Empty"), []float64{first}},
	} {
		host := &toleranceLog{Caller: desk}
		read, err := hostlink.New(host).ReadForStudy(c.s, "pipe")
		if err != nil {
			t.Fatal(err)
		}
		if bore := read.Faces[0]; !isNear(domain.Area(bore), domain.Area(snap.Faces[0])) {
			t.Errorf("%s: got a bore of %g m², want %g m²", name, domain.Area(bore), domain.Area(snap.Faces[0]))
		}
		if !slices.EqualFunc(host.tolerances, c.want, func(a, b float64) bool { return math.Abs(a-b) <= 1e-9*b }) {
			t.Errorf("%s: got the tolerances %v cm, want %v cm", name, host.tolerances, c.want)
		}
	}
}

func TestReadForStudyNamesWhatIsMissing(t *testing.T) {
	desk, snap := pipeDesk()
	s := flowtest.PipeStudy(snap)
	if _, err := hostlink.New(desk).ReadForStudy(s, "gone"); err == nil || !strings.Contains(err.Error(), `"gone"`) {
		t.Errorf("got the error %v, want the key of the missing body", err)
	}
	for _, method := range []string{wire.MethodBodyList, wire.MethodBodyRangeBox, wire.MethodBodyCalculateFacets} {
		desk.FailNext(method, "no answer")
		if _, err := hostlink.New(desk).ReadForStudy(s, "pipe"); err == nil || !strings.Contains(err.Error(), "no answer") {
			t.Errorf("%s: got the error %v, want the text of the host", method, err)
		}
	}
	for _, box := range []string{"{}", `{"min":[0,0,0],"max":[0,0,0]}`} {
		host := cannedHost{desk, map[string]string{wire.MethodBodyRangeBox: box}}
		if _, err := hostlink.New(host).ReadForStudy(s, "pipe"); err == nil || !strings.Contains(err.Error(), "box") {
			t.Errorf("%s: got the error %v, want an error about the box", box, err)
		}
	}
}

func TestFaceKeyForms(t *testing.T) {
	for reference, want := range map[string]string{
		"face:0a1b2c": "0a1b2c", "0a1b2c": "0a1b2c",
		"edge:0a1b2c": "", "body/0": "", "face/Zm9v": "", "face:": "", "": "", "face:xyz1": "",
		"occurrence/1/face:0a1b2c": "", "face:face:0a": "",
	} {
		if key, ok := hostlink.FaceKey(reference); key != want || ok != (want != "") {
			t.Errorf("%q: got %q and %v, want %q", reference, key, ok, want)
		}
	}
}

func TestFaceReferenceIsTheFormOfASelection(t *testing.T) {
	if key, ok := hostlink.FaceKey(hostlink.FaceReference("0a1b2c")); key != "0a1b2c" || !ok {
		t.Errorf("got the key %q (face: %v), want the one from before", key, ok)
	}
}

func ExampleFaceKey() {
	key, ok := hostlink.FaceKey("face:0a1b2c")
	fmt.Println(key, ok)
	// Output: 0a1b2c true
}
