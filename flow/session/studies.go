// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"fmt"
	"slices"

	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const sayNoBody = "The part has no solid body. A flow study needs a solid body."

// writable gives the studies of the part in front. It gives nil after a message to the user
// when nothing can change.
func (s *studio) writable() (*openBook, error) {
	if s.front == nil {
		return nil, s.bench.say(sayNoPart)
	}
	if s.front.locked != "" {
		return nil, s.bench.say(s.front.locked)
	}
	return s.front, nil
}

// chosen gives the selected study of the part in front, or nil after a message.
func (s *studio) chosen() (*openBook, *studybook.Entry, error) {
	b, err := s.writable()
	if b == nil || err != nil {
		return nil, nil, err
	}
	entry, found := b.book.Find(b.selected)
	if !found {
		return nil, nil, s.bench.say(sayNoStudy)
	}
	return b, entry, nil
}

// newStudy saves the study at once, so the undo of the desktop removes it.
func (s *studio) newStudy() error {
	if !s.bench.inside {
		if err := s.open(); err != nil {
			return err
		}
	}
	b, err := s.writable()
	if b == nil || err != nil {
		return err
	}
	bodyKey, err := s.bodyForStudy()
	if err != nil {
		return err
	}
	if bodyKey == "" {
		return s.bench.say(sayNoBody)
	}
	b.book.Add(b.freeName("Study", len(b.book.Entries)+1), bodyKey)
	b.selectNear(len(b.book.Entries))
	return s.saveAndShow(b)
}

// bodyForStudy is the only solid, that of the selected face, or the first one. The user can
// change it in the inspector. It is "" for a part without a solid.
func (s *studio) bodyForStudy() (string, error) {
	solids, err := s.bench.link.SolidBodies()
	if err != nil || len(solids) == 0 {
		return "", err
	}
	if len(solids) == 1 {
		return solids[0].Key, nil
	}
	selection, err := s.bench.link.Client().Model().Selection()
	if err != nil {
		return "", err
	}
	for _, reference := range selection.Refs {
		if i := bodyWithFace(solids, reference); i >= 0 {
			return solids[i].Key, nil
		}
	}
	return solids[0].Key, nil
}

func bodyWithFace(solids []hostlink.Body, reference string) int {
	key, isFace := hostlink.FaceKey(reference)
	return slices.IndexFunc(solids, func(b hostlink.Body) bool { return isFace && slices.Contains(b.FaceKeys, key) })
}

// freeName adds the first free number. A number of 1 or less is not written.
func (b *openBook) freeName(base string, number int) string {
	for ; ; number++ {
		name := base
		if number > 0 {
			name = fmt.Sprintf("%s %d", base, number)
		}
		if !slices.ContainsFunc(b.book.Entries, func(e studybook.Entry) bool { return e.Study.Name == name }) {
			return name
		}
	}
}

func (s *studio) copyStudy() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	name := b.freeName(copyName(entry.Study.Name), 0)
	copied, err := b.book.Copy(entry.Study.ID)
	if err != nil {
		return err
	}
	copied.Study.Name = name
	b.selectNear(len(b.book.Entries))
	return s.saveAndShow(b)
}

// copyName leaves space for a number, so that the inspector permits the name.
func copyName(name string) string {
	const suffix = " copy"
	letters := []rune(name)
	return string(letters[:min(len(letters), panels.LongestName-len(suffix)-len(" 9999"))]) + suffix
}

// removeOpening also removes the conditions of the opening, with the texts of their controls.
func (s *studio) removeOpening() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	id, patch := panels.ParseRow(b.row)
	if id != b.selected || patch == "" {
		return s.bench.say(sayNoOpening)
	}
	entry.Study.RemoveOpening(patch)
	entry.Study.Conditions = slices.DeleteFunc(entry.Study.Conditions, func(c study.Condition) bool { return c.Patch == patch })
	b.forgetTexts(entry.Study)
	b.repairSelection()
	return s.saveAndShow(b)
}
