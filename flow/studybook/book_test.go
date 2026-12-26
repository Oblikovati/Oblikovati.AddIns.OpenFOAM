// SPDX-License-Identifier: GPL-3.0-or-later

package studybook_test

import (
	"reflect"
	"regexp"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// fullBook has one entry with each field of the book, and one without a run.
func fullBook() studybook.Book {
	b := studybook.Book{Format: studybook.Format}
	e := b.Add("Pipe", "body-1")
	e.Study.AddOpening("end-0", 1)
	e.Study.SetWitness("L0001", study.LoopWitness{AreaM2: 7.8e-5, Holes: 1})
	e.Fluid = studybook.FluidChoice{Library: "Water", Celsius: 20}
	e.Run = &studybook.RunSummary{
		StudyDigest: e.Study.Digest(), Fingerprint: "f1", RuntimeLabel: "native 2612",
		Version: foamrun.Version{API: 2612}, Outcome: pipeline.NotConverged, PressureUnit: "bar", Reason: "not stable",
		Source:   &study.Source{Kind: study.SourceCondition, ID: "inlet"},
		Values:   []pipeline.ReportedValue{{Name: "pressureDrop", Unit: "Pa", Definition: "d", Value: 1.5, Outcome: pipeline.NotConverged}},
		Warnings: []string{"w"},
	}
	b.Add("Second", "body-2")
	return b
}

func TestAddGivesAnIDThatTheCaseStorePermits(t *testing.T) {
	store, err := pipeline.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var b studybook.Book
	seen := map[string]bool{}
	for range 100 {
		id := b.Add("Pipe", "body").Study.ID
		if _, err := store.CaseFolder(id); err != nil || seen[id] || !regexp.MustCompile(`^S[A-Z2-7]{12}$`).MatchString(id) {
			t.Fatalf("got the ID %q (%v), want a new ID of S and 12 characters", id, err)
		}
		seen[id] = true
	}
}

func TestAddMakesADefaultStudy(t *testing.T) {
	var b studybook.Book
	e := b.Add("Pipe", "body-1")
	want := study.New(e.Study.ID, "Pipe")
	if !reflect.DeepEqual(e.Study, want) || e.BodyKey != "body-1" || e.Run != nil || len(b.Entries) != 1 {
		t.Errorf("got %+v, want %+v on body-1 without a run", e, want)
	}
}

func TestFind(t *testing.T) {
	b := fullBook()
	id := b.Entries[1].Study.ID
	if e, found := b.Find(id); !found || e != &b.Entries[1] {
		t.Errorf("got %v %v, want the second entry", e, found)
	}
	if e, found := b.Find("S0"); found || e != nil {
		t.Errorf("got %v %v, want nothing", e, found)
	}
}

func TestCopyIsIndependent(t *testing.T) {
	b := fullBook()
	id := b.Entries[0].Study.ID
	got, err := b.Copy(id)
	if err != nil {
		t.Fatal(err)
	}
	first := b.Entries[0]
	if got.Study.ID == id || got.Run != nil || got.BodyKey != first.BodyKey || got.Fluid != first.Fluid || len(b.Entries) != 3 {
		t.Fatalf("got %+v, want a copy with a new ID and no run", got)
	}
	got.Study.Openings[0].Witness.Holes = 9
	got.Study.Openings[0].FaceKey = "other"
	if o := first.Study.Openings[0]; o.FaceKey != "end-0" || o.Witness.Holes != 1 {
		t.Errorf("got %+v in the source, want no change", o)
	}
}

func TestCopyAndRemoveRefuseAnUnknownID(t *testing.T) {
	b := fullBook()
	_, copyErr := b.Copy("S404")
	for _, err := range []error{copyErr, b.Remove("S404")} {
		if err == nil || !regexp.MustCompile(`"S404".*expected`).MatchString(err.Error()) {
			t.Errorf("got %v, want an error that names S404", err)
		}
	}
}

func TestRemove(t *testing.T) {
	b := fullBook()
	first, second := b.Entries[0].Study.ID, b.Entries[1].Study.ID
	if err := b.Remove(first); err != nil || len(b.Entries) != 1 || b.Entries[0].Study.ID != second {
		t.Errorf("got %v and %+v, want only the second entry", err, b.Entries)
	}
}

func TestFreshness(t *testing.T) {
	e := fullBook().Entries[0]
	noRun := e
	noRun.Run = nil
	changed, renamed := e, e
	changed.Study.Mesh.CellsAcrossOpening++
	renamed.Study.Name = "Other"
	cases := []struct {
		entry       studybook.Entry
		fingerprint string
		want        studybook.Freshness
	}{
		{e, "f1", studybook.Fresh},
		{e, "f2", studybook.Stale},
		{changed, "f1", studybook.Stale},
		{renamed, "f1", studybook.Fresh},
		{noRun, "f1", studybook.NoRun},
	}
	for i, c := range cases {
		if got := c.entry.Freshness(c.fingerprint); got != c.want {
			t.Errorf("case %d: got %q, want %q", i, got, c.want)
		}
	}
}
