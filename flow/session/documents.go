// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	sayDamaged   = "Flow cannot read the studies of this document. They stay in the document without a change."
	sayLargeBook = "The flow studies make this document large. Delete the studies that you do not need."
)

// openBook is the studies of one open document. The ID of the document finds it, because two
// documents can have one name.
type openBook struct {
	document      hostlink.Document
	book          studybook.Book
	raw           string                       // the text in the document, as Flow last read or wrote it
	read          bool                         // raw is known
	locked        string                       // why nothing can change, or ""
	selected      string                       // study ID
	row           string                       // the selected row of the tree
	bodies        []panels.BodyChoice          // nil while they are not known
	change        int                          // the number of the last change of the part
	readings      map[string]reading           // for each study that was selected or has a run
	texts         map[string]map[string]string // study ID and control to the text as the user typed it
	results       map[string]runResult         // of runs that ended, until they are in the document
	forceCache    map[string]runForceCache     // cached origin forces per study for the last run
	selectedValue string                       // selected row key in Results table (view state only)
}

// look finds the document in front and reads its studies.
func (s *studio) look() error {
	if err := s.flush(); err != nil {
		return err
	}
	document, found, err := s.bench.link.ActiveDocument()
	if err != nil {
		return err
	}
	if !found || document.Type != partType {
		s.front = nil
		return nil
	}
	b := s.bookOf(document)
	if b != s.front { // the changes of the time behind a different document are not known
		s.front = b
		b.change++
	}
	return errors.Join(s.readAgain(b), s.readBodies(b))
}

func (s *studio) bookOf(document hostlink.Document) *openBook {
	b, known := s.books[document.ID]
	if !known {
		b = &openBook{
			row: panels.RootRow, readings: map[string]reading{},
			results: map[string]runResult{}, forceCache: map[string]runForceCache{},
		}
		s.books[document.ID] = b
	}
	b.document = document
	return b
}

// readAgain keeps the studies when the text did not change, also those that a failed save did
// not write. Without a good first reading, no path can write.
func (s *studio) readAgain(b *openBook) error {
	raw, _, err := s.bench.link.LoadBook(b.document.ID)
	if err != nil {
		if !b.read {
			b.locked = sayDamaged
		}
		return err
	}
	if !b.read || raw != b.raw {
		s.adopt(b, raw)
	}
	return nil
}

// adopt takes a text of the document, for example after an undo. The texts that the user typed
// belong to the studies from before.
func (s *studio) adopt(b *openBook, raw string) {
	book, err := studybook.Decode(raw)
	if err != nil {
		s.deps.Log.Warn("the studies of a document cannot be read", "error", err)
	}
	b.raw, b.read, b.book, b.locked = raw, true, book, lockReason(err)
	b.texts = map[string]map[string]string{}
	b.repairSelection()
	s.dropTyping(b)
}

func lockReason(err error) string {
	if err == nil {
		return ""
	}
	if newer, isNewer := errors.AsType[study.NewerFormatError](err); isNewer {
		return fmt.Sprintf("A newer Flow wrote these studies (format %d). This Flow reads format %d. The studies stay without a change.", newer.Found, newer.Supported)
	}
	return sayDamaged
}

func (s *studio) readBodies(b *openBook) error {
	solids, err := s.bench.link.SolidBodies()
	if err != nil {
		return err
	}
	b.bodies = []panels.BodyChoice{}
	for _, solid := range solids {
		b.bodies = append(b.bodies, panels.BodyChoice{Key: solid.Key, Name: solid.Name})
	}
	return nil
}

// save writes the studies, and never those that Flow cannot read. After an error the studies
// stay in the memory, and the next save writes them.
func (s *studio) save(b *openBook) error {
	if b.locked != "" {
		return errors.New(b.locked)
	}
	raw, err := studybook.Encode(b.book)
	if err != nil || raw == b.raw {
		return err
	}
	if err := s.bench.link.SaveBook(b.document.ID, raw); err != nil {
		return err
	}
	b.raw = raw
	if len(raw) > studybook.LargeBook {
		return s.bench.say(sayLargeBook)
	}
	return nil
}

func (s *studio) saveAndShow(b *openBook) error { return errors.Join(s.save(b), s.show()) }

// activated comes with each document that goes to the front, also one that is there already.
func (s *studio) activated(document uint64) error {
	if !s.bench.inside {
		return s.bench.hideLayers()
	}
	if s.front != nil && s.front.document.ID == document {
		return nil
	}
	return s.lookAndShow()
}

func (s *studio) lookAndShow() error { return errors.Join(s.look(), s.show()) }

// closed ends the workbench after the last part closed. The host keeps the environment then.
func (s *studio) closed(document uint64) error {
	told := s.forget(document)
	if !s.bench.inside {
		return told
	}
	if s.front != nil && s.front.document.ID != document {
		return errors.Join(told, s.show()) // a study in front can wait for a run of the closed document
	}
	return errors.Join(told, s.leaveClosed())
}

// forget drops all that Flow has of a closed document. Its runs go on, and the next open finds
// their results in the case folders.
func (s *studio) forget(document uint64) error {
	b, known := s.books[document]
	s.dropTyping(b) // the document does not take a value any more
	delete(s.books, document)
	s.bench.forgetLayers(document)
	s.forgetLeakOf(document)
	s.runs.forget(document)
	if !known || len(b.results) == 0 {
		return nil
	}
	return s.bench.say(sayKept)
}

// leaveClosed goes from the closed document to the one that is in front now.
func (s *studio) leaveClosed() error {
	s.front = nil
	open, err := s.bench.hasPart()
	if err != nil {
		return err
	}
	if !open {
		return s.finish()
	}
	return s.lookAndShow()
}

// modelChanged comes after each change of a document, also after a save of Flow. The event has
// only the name of the document, and one event can be for two changes. Thus Flow reads the
// studies and later the part after each one, and their contents tell what changed. The part can
// be a different one also when the studies cannot be read.
//
// The host can close the document before Flow gets the event of its last change. The document is
// then not in front any more, and the event of the close, or of the next document, comes later.
func (s *studio) modelChanged() error {
	b := s.front
	if !s.bench.inside || b == nil {
		return nil
	}
	err := s.readAgain(b)
	if err != nil {
		if inFront, frontErr := isInFront(s.bench.link, b.document.ID); frontErr == nil && !inFront {
			return nil
		}
	}
	s.partChanged(b)
	return errors.Join(err, s.show())
}

// choose is false, and changes nothing, for a study, opening, or view that is not there any more.
func (b *openBook) choose(row string) bool {
	id, _ := panels.ParseRow(row)
	if id == "" {
		b.row = row
		return true
	}
	entry, found := b.book.Find(id)
	if !found || !rowExists(*entry, row) {
		return false
	}
	if b.selected != id {
		b.selectedValue = ""
	}
	b.row, b.selected = row, id
	return true
}

func rowExists(entry studybook.Entry, row string) bool {
	if _, patch := panels.ParseRow(row); patch != "" && !hasOpening(entry.Study, patch) {
		return false
	}
	if _, patch, isWall := panels.ParseWallRow(row); isWall && !hasWallCondition(entry.Study, patch) {
		return false
	}
	if _, localID, isLocal := panels.ParseMeshSizeRow(row); isLocal && !hasLocalMeshSize(entry.Study, localID) {
		return false
	}
	if _, viewID, isView := panels.ParseViewRow(row); isView && !entry.Views.HasID(viewID) {
		return false
	}
	return true
}

func hasOpening(s study.Study, patch study.PatchID) bool {
	return slices.ContainsFunc(s.Openings, func(o study.Opening) bool { return o.Patch == patch })
}

func hasWallCondition(s study.Study, patch study.PatchID) bool {
	return slices.ContainsFunc(s.Conditions, func(c study.Condition) bool { return c.Patch == patch && c.Kind.IsWall() })
}

// repairSelection is for studies, openings, wall conditions, and views that are not there any more.
func (b *openBook) repairSelection() {
	entry, found := b.book.Find(b.selected)
	if !found {
		b.selectNear(0)
		return
	}
	id, patch := panels.ParseRow(b.row)
	_, wallPatch, isWall := panels.ParseWallRow(b.row)
	_, localID, isLocal := panels.ParseMeshSizeRow(b.row)
	_, viewID, isView := panels.ParseViewRow(b.row)
	lost := id != b.selected || patch != "" && !hasOpening(entry.Study, patch) ||
		isWall && !hasWallCondition(entry.Study, wallPatch) ||
		isLocal && !hasLocalMeshSize(entry.Study, localID) ||
		isView && !entry.Views.HasID(viewID)
	if id != "" && lost {
		b.row = panels.StudyRow(b.selected)
	}
}

// selectNear selects the study at a place of the book, or the last one before it.
func (b *openBook) selectNear(place int) {
	b.selected, b.row, b.selectedValue = "", panels.RootRow, ""
	if count := len(b.book.Entries); count != 0 {
		b.selected = b.book.Entries[min(place, count-1)].Study.ID
		b.row = panels.StudyRow(b.selected)
	}
}
