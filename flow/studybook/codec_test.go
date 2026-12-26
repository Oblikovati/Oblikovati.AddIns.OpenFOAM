// SPDX-License-Identifier: GPL-3.0-or-later

package studybook_test

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

func encoded(t testing.TB, b studybook.Book) string {
	t.Helper()
	raw, err := studybook.Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRoundTripIsEqual(t *testing.T) {
	b := fullBook()
	raw := encoded(t, b)
	got, err := studybook.Decode(raw)
	if err != nil || !reflect.DeepEqual(got, b) {
		t.Fatalf("got %+v, %v; want %+v", got, err, b)
	}
	if again := encoded(t, got); again != raw {
		t.Errorf("got %s, want the equal bytes %s", again, raw)
	}
}

func TestBookUsesTheEncodingOfAStudy(t *testing.T) {
	b := fullBook()
	study1, err := study.Encode(b.Entries[0].Study)
	if err != nil {
		t.Fatal(err)
	}
	if raw := encoded(t, b); !strings.Contains(raw, `"study":`+string(study1)) {
		t.Errorf("got %s, want the study %s in it", raw, study1)
	}
}

func TestEmptyTextIsAnEmptyBook(t *testing.T) {
	got, err := studybook.Decode("")
	if err != nil || got.Format != studybook.Format || len(got.Entries) != 0 {
		t.Fatalf("got %+v, %v; want an empty book", got, err)
	}
	if raw := encoded(t, studybook.Book{}); raw != `{"format":1}` {
		t.Errorf("got %s for a zero book", raw)
	}
}

func TestNewerBookIsRefusedByNumber(t *testing.T) {
	for name, raw := range map[string]string{
		"book":                           `{"format":2,"newField":true}`,
		"study":                          `{"format":1,"entries":[{"study":{"format":2,"newField":true}}]}`,
		"after a bad one":                `{"format":1,"entries":[{"study":{"format":1,"colour":"red"}},{"study":{"format":2}}]}`,
		"with a new field of the book":   `{"format":1,"colours":3,"entries":[{"study":{"format":2}}]}`,
		"with a new field of the entry":  `{"format":1,"entries":[{"study":{"format":2},"colour":"red"}]}`,
		"with a new field of the run":    `{"format":1,"entries":[{"study":{"format":2},"run":{"colour":"red"}}]}`,
		"after an entry of a wrong form": `{"format":1,"entries":[7,{"study":"text","bodyKey":7},{"study":{"format":2}}]}`,
		"after a good one":               `{"format":1,"entries":[{"study":{"format":1,"id":"S1"}},{"study":{"format":2,"id":"S2"}}]}`,
	} {
		_, err := studybook.Decode(raw)
		if newer, isNewer := errors.AsType[study.NewerFormatError](err); !isNewer || newer != (study.NewerFormatError{Found: 2, Supported: 1}) {
			t.Fatalf("%s: got %v, want a NewerFormatError for 2", name, err)
		}
		if !strings.Contains(err.Error(), "format 2") || !strings.Contains(err.Error(), "1") {
			t.Errorf("%s: got %q, want both numbers", name, err)
		}
	}
}

func TestUnknownFieldIsRefused(t *testing.T) {
	for _, raw := range []string{
		`{"format":1,"colour":"red"}`,
		`{"format":1,"entries":[{"colour":"red"}]}`,
		`{"format":1,"entries":[{"study":{"format":1,"colour":"red"}}]}`,
		`{"format":1,"entries":[{"study":{"format":1},"run":{"colour":"red"}}]}`,
	} {
		if _, err := studybook.Decode(raw); err == nil || !strings.Contains(err.Error(), "colour") {
			t.Errorf("%s: got %v, want an error that names colour", raw, err)
		}
	}
}

func TestDecodeRefusesBadInput(t *testing.T) {
	two := `{"format":1,"entries":[{"study":{"format":1,"id":"S7"}},{"study":{"format":1,"id":"S7"}}]}`
	cases := []struct{ raw, part string }{
		{`not json`, "JSON"},
		{`{}`, "format 0"},
		{`null`, "format 0"},
		{`{"format":1} {}`, "JSON"},
		{`{"format":1}x`, "JSON"},
		{two, `"S7"`},
		{`{"format":1,"entries":[{}]}`, "study"},
		{`{"format":1,"entries":[{"study":{"format":9}}]}`, "format 9"},
		{`{"format":1}` + strings.Repeat(" ", 16<<20), "16777216"},
	}
	for _, c := range cases {
		if _, err := studybook.Decode(c.raw); err == nil || !strings.Contains(err.Error(), c.part) {
			t.Errorf("%.80s: got %v, want an error with %q", c.raw, err, c.part)
		}
	}
}

func TestEncodeRefusesWhatDecodeCannotRead(t *testing.T) {
	twice := fullBook()
	twice.Entries[1].Study.ID = twice.Entries[0].Study.ID
	large := fullBook()
	large.Entries[0].BodyKey = strings.Repeat("k", 16<<20)
	infinite := fullBook()
	infinite.Entries[0].Run.Values[0].Value = math.Inf(1)
	badStudy := fullBook()
	badStudy.Entries[0].Study.Fluid.DensityKgM3 = math.NaN()
	for i, b := range []studybook.Book{twice, large, infinite, badStudy} {
		if raw, err := studybook.Encode(b); err == nil || raw != "" {
			t.Errorf("case %d: got %d bytes and %v, want an error", i, len(raw), err)
		}
	}
}

func FuzzDecode(f *testing.F) {
	raw := encoded(f, fullBook())
	for _, seed := range []string{"", "{}", "null", "[", raw, raw[:len(raw)/2], `{"format":1,"entries":[null]}`, `{"format":1e99}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		b, err := studybook.Decode(raw)
		if err != nil {
			return
		}
		again := encoded(t, b)
		second, err := studybook.Decode(again)
		if err != nil || encoded(t, second) != again {
			t.Errorf("got %v for %q, want a stable book", err, again)
		}
	})
}
