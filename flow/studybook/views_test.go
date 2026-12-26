// SPDX-License-Identifier: GPL-3.0-or-later

package studybook_test

import (
	"reflect"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

func sampleViews() studybook.Views {
	var v studybook.Views
	v.Quantity = studybook.Speed
	v.NoWalls = true
	v.Sections = []studybook.Section{{ID: v.NewID(), Name: "Mid", AtM: [3]float64{0.05, 0, 0}, Normal: [3]float64{1, 0, 0}, SizeM: 0.04}}
	v.Streams = []studybook.Stream{{ID: v.NewID(), Name: "Inlet", Opening: "L0001", PointsM: [][3]float64{{0, 0, 0}}, Count: 20}}
	v.Probes = []studybook.Probe{{ID: v.NewID(), Name: "Axis", AtM: [3]float64{0.05, 0, 0}, Normal: [3]float64{1, 0, 0}}}
	v.Forces = []studybook.ForceGroup{{ID: v.NewID(), Name: "Bore", Walls: []study.PatchID{"F0001"}, AtM: [3]float64{0, 0, 0}, Axis: [3]float64{1, 0, 0}}}
	return v
}

func TestViewsDoNotChangeTheDigest(t *testing.T) {
	e := fullBook().Entries[0]
	before := e.Study.Digest()
	e.Views = sampleViews()
	if got := e.Study.Digest(); got != before {
		t.Errorf("got digest %q after adding views, want %q", got, before)
	}
	if got := e.Freshness("f1"); got != studybook.Fresh {
		t.Errorf("got freshness %q after adding views, want Fresh", got)
	}
}

func TestBookWithoutViewsStaysValid(t *testing.T) {
	b := fullBook()
	raw := encoded(t, b)
	if strings.Contains(raw, `"views"`) {
		t.Errorf("zero views appeared in JSON: %s", raw)
	}
	got, err := studybook.Decode(raw)
	if err != nil || !reflect.DeepEqual(got, b) {
		t.Fatalf("got %+v, %v; want %+v", got, err, b)
	}
	if q := got.Entries[0].Views.EffectiveQuantity(); q != studybook.Pressure {
		t.Errorf("got effective quantity %q, want %q", q, studybook.Pressure)
	}
}

func TestCopyOfAStudyHasItsViews(t *testing.T) {
	b := fullBook()
	b.Entries[0].Views = sampleViews()
	got, err := b.Copy(b.Entries[0].Study.ID)
	if err != nil {
		t.Fatal(err)
	}
	first := b.Entries[0]
	if !reflect.DeepEqual(got.Views, first.Views) {
		t.Fatalf("got views %+v, want %+v", got.Views, first.Views)
	}
	got.Views.Sections[0].Name = "Moved"
	got.Views.Streams[0].PointsM[0][0] = 9
	got.Views.Probes[0].Name = "Other"
	got.Views.Forces[0].Walls[0] = "F0099"
	if first.Views.Sections[0].Name != "Mid" || first.Views.Streams[0].PointsM[0][0] != 0 ||
		first.Views.Probes[0].Name != "Axis" || first.Views.Forces[0].Walls[0] != "F0001" {
		t.Errorf("mutating the copy changed the source views: %+v", first.Views)
	}
}

func TestIDOfARemovedViewIsNotUsedAgain(t *testing.T) {
	var v studybook.Views
	first := v.NewID()
	v.Sections = []studybook.Section{{ID: first, Name: "Mid"}}
	v.Sections = nil
	second := v.NewID()
	if first != "V0001" || second != "V0002" || v.Next != 2 {
		t.Errorf("got IDs %q, %q and Next %d; want V0001, V0002 and 2", first, second, v.Next)
	}
}

func TestValuesOfTheViewsStayAfterSaveAndOpen(t *testing.T) {
	b := fullBook()
	b.Entries[0].Views = sampleViews()
	b.Entries[0].Run.ViewValues = []pipeline.ReportedValue{
		{Name: "probe.V0003.speed", Unit: "m/s", Definition: "speed at axis", Value: 0.004, Outcome: pipeline.Complete},
		{Name: "force.V0004.along.total", Unit: "N", Definition: "force on bore", Value: 5.3e-6, Outcome: pipeline.Complete},
	}
	raw := encoded(t, b)
	got, err := studybook.Decode(raw)
	if err != nil || !reflect.DeepEqual(got, b) {
		t.Fatalf("got %+v, %v; want %+v", got, err, b)
	}
}

func TestFindSectionAndRemoveView(t *testing.T) {
	v := sampleViews()
	sec, ok := v.FindSection("V0001")
	if !ok || sec.Name != "Mid" {
		t.Fatalf("got section %+v (ok=%v), want Mid", sec, ok)
	}
	if _, ok := v.FindSection("V9999"); ok {
		t.Error("found unknown section")
	}
	if fg, ok := v.FindForce("V0004"); !ok || fg.Name != "Bore" {
		t.Fatalf("got force %+v (ok=%v), want Bore", fg, ok)
	}
	if _, ok := v.FindForce("V9999"); ok {
		t.Error("found unknown force group")
	}
	if v.Remove("") || v.Remove("V9999") {
		t.Error("Remove returned true for empty or unknown ID")
	}
	for _, id := range []string{"V0001", "V0002", "V0003", "V0004"} {
		if !v.Remove(id) || v.HasID(id) {
			t.Errorf("Remove(%q) failed or left view present", id)
		}
	}
}
