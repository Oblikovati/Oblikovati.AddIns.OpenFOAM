// SPDX-License-Identifier: GPL-3.0-or-later

// Package studybook is the text that Flow keeps in a CAD document (ADR-0013): all
// studies of a part, and a summary of the last run of each study. The document goes
// to other persons, so the book has no path of this computer and no text of a log.
package studybook

import (
	"fmt"
	"slices"

	"oblikovati.org/flow/flow/study"
)

// Format is the newest book format that this package reads. After the first release, each new field
// of the book, of an entry, of its fluid, or of its run needs a new number here, also an optional
// field. A Flow that does not know a field refuses the book, and only a new number lets it tell the
// user that a newer Flow wrote it. A new field of a study needs a new study.EnvelopeFormat.
const Format = 1

// LargeBook is the size in bytes above which the session shows a warning.
const LargeBook = 256 * 1024

// Entry is one study of the book, the body that it is for, its views, and its last run.
type Entry struct {
	Study   study.Study
	BodyKey string
	Fluid   FluidChoice
	Views   Views       // beside the study; never enters Study.Digest()
	Run     *RunSummary // nil before the first run
}

// FluidChoice is the fluid of the library and its temperature. Library is "" for a
// study with its own values.
type FluidChoice struct {
	Library string  `json:"library"`
	Celsius float64 `json:"celsius"`
}

// Book is all studies of a document.
type Book struct {
	Format  int
	Entries []Entry
}

// Freshness tells if the last run of an entry is for the present study and part.
type Freshness string

// The freshness values. Only Fresh lets a text say that the result is valid. Checking and
// Unknown come from a caller that does not have the geometry of the present part.
const (
	NoRun    Freshness = "NoRun"
	Fresh    Freshness = "Fresh"
	Stale    Freshness = "Stale"
	Checking Freshness = "Checking" // the reading of the part is not there yet
	Unknown  Freshness = "Unknown"  // the reading of the part failed
)

// Add puts a new default study for a body at the end of the book. The pointer is
// valid until the entries of the book change.
//
//	entry := book.Add("Pipe", bodyKey)
func (b *Book) Add(name, bodyKey string) *Entry {
	return b.push(Entry{Study: study.New(newStudyID(), name), BodyKey: bodyKey})
}

// Copy puts a copy of an entry at the end of the book. The copy has a new ID and no
// run, and it shares no memory with its source.
//
//	entry, err := book.Copy("SABCDEFGHIJKL")
func (b *Book) Copy(id string) (*Entry, error) {
	source, found := b.Find(id)
	if !found {
		return nil, unknownStudy(id)
	}
	copied, err := copyStudy(source.Study)
	if err != nil {
		return nil, fmt.Errorf("copy study %q: %w", id, err)
	}
	copied.ID = newStudyID()
	return b.push(Entry{Study: copied, BodyKey: source.BodyKey, Fluid: source.Fluid, Views: source.Views.clone()}), nil
}

// Remove takes an entry out of the book.
//
//	err := book.Remove("SABCDEFGHIJKL")
func (b *Book) Remove(id string) error {
	i := b.index(id)
	if i < 0 {
		return unknownStudy(id)
	}
	b.Entries = slices.Delete(b.Entries, i, i+1)
	return nil
}

// Find gives the entry of a study. The pointer is valid until the entries of the
// book change.
//
//	entry, found := book.Find("SABCDEFGHIJKL")
func (b *Book) Find(id string) (*Entry, bool) {
	i := b.index(id)
	if i < 0 {
		return nil, false
	}
	return &b.Entries[i], true
}

// Freshness compares the last run with the study and with the geometry fingerprint
// of the part.
//
//	stale := entry.Freshness(snapshot.Fingerprint()) == studybook.Stale
func (e Entry) Freshness(fingerprint string) Freshness {
	if e.Run == nil {
		return NoRun
	}
	digest := e.Study.Digest() // "" for a study that cannot be encoded
	if digest == "" || e.Run.StudyDigest != digest || e.Run.Fingerprint != fingerprint {
		return Stale
	}
	return Fresh
}

func (b *Book) push(e Entry) *Entry {
	b.Entries = append(b.Entries, e)
	return &b.Entries[len(b.Entries)-1]
}

func (b *Book) index(id string) int {
	return slices.IndexFunc(b.Entries, func(e Entry) bool { return e.Study.ID == id })
}

// copyStudy goes through the codec, which also copies each list and pointer.
func copyStudy(s study.Study) (study.Study, error) {
	raw, err := study.Encode(s)
	if err != nil {
		return study.Study{}, err
	}
	return study.Decode(raw)
}

func unknownStudy(id string) error {
	return fmt.Errorf("study %q: expected the ID of a study of the book", id)
}
