// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

const partKind = "part"

func (d *Desk) listDocuments(noArguments) (wire.ListDocumentsResult, error) {
	result := wire.ListDocumentsResult{Documents: []wire.DocumentInfo{}}
	for _, part := range d.documents {
		if part == nil {
			continue
		}
		result.Documents = append(result.Documents, wire.DocumentInfo{ID: part.id, Name: part.name, Type: part.kind, Visible: true, Active: part == d.active})
	}
	return result, nil
}

func (d *Desk) listInterests(args wire.ListDocumentInterestsArgs) (wire.ListDocumentInterestsResult, error) {
	part, err := d.open(args.Document)
	if err != nil {
		return wire.ListDocumentInterestsResult{}, err
	}
	return wire.ListDocumentInterestsResult{Interests: part.interests}, nil
}

// addInterest replaces the record with the same client and name, as the host does.
func (d *Desk) addInterest(args wire.AddDocumentInterestArgs) error {
	part, err := d.open(args.Document)
	if err != nil {
		return err
	}
	record := args.Interest
	if err := checkInterest(record); err != nil {
		return err
	}
	if record.InterestType == 0 {
		record.InterestType = types.Interested
	}
	d.editInterests(part, withRecord(part.interests, record))
	return nil
}

// withRecord gives a new list, because the undo steps hold the old one.
func withRecord(records []types.DocumentInterestRecord, record types.DocumentInterestRecord) []types.DocumentInterestRecord {
	records = slices.Clone(records)
	if i := interestIndex(records, record.ClientID, record.Name); i >= 0 {
		records[i] = record
		return records
	}
	return append(records, record)
}

func checkInterest(record types.DocumentInterestRecord) error {
	if record.ClientID == "" || record.Name == "" {
		return fmt.Errorf("interest (%q, %q): expected nonempty client ID and name", record.ClientID, record.Name)
	}
	known := []types.DocumentInterestType{0, types.InterestNone, types.Interested}
	if !slices.Contains(known, record.InterestType) {
		return fmt.Errorf("interest strength %d: expected 0, %d or %d", record.InterestType, types.InterestNone, types.Interested)
	}
	return nil
}

func interestIndex(records []types.DocumentInterestRecord, client, name string) int {
	return slices.IndexFunc(records, func(r types.DocumentInterestRecord) bool { return r.ClientID == client && r.Name == name })
}

func (d *Desk) removeInterest(args wire.RemoveDocumentInterestArgs) error {
	part, err := d.open(args.Document)
	if err != nil {
		return err
	}
	i := interestIndex(part.interests, args.ClientID, args.Name)
	if i < 0 {
		return fmt.Errorf("document %d interest (%q, %q): expected an existing pair", args.Document, args.ClientID, args.Name)
	}
	d.editInterests(part, slices.Delete(slices.Clone(part.interests), i, i+1))
	return nil
}

// editInterests makes one undo step. The host does not tell what changed.
func (d *Desk) editInterests(part *openDocument, records []types.DocumentInterestRecord) {
	part.undo = append(part.undo, part.interests)
	part.interests = records
	d.announceChange(part)
}

func (d *Desk) announceChange(part *openDocument) {
	announce(d, wire.ModelChangedEvent{Type: wire.EventModelChanged, Document: part.name, Changes: 1})
}

// Undo takes back the last edit of an interest record in the active document, as the undo
// of the user does. The host sends model.changed. Without such an edit nothing occurs.
//
//	desk.Undo()
func (d *Desk) Undo() {
	d.change(func() {
		if d.active == nil || len(d.active.undo) == 0 {
			return
		}
		last := len(d.active.undo) - 1
		d.active.interests, d.active.undo = d.active.undo[last], d.active.undo[:last]
		d.announceChange(d.active)
	})
}

// activePart is the document that the methods for bodies read.
func (d *Desk) activePart() (*openDocument, error) {
	if d.active == nil {
		return nil, errors.New("part: no active document")
	}
	if d.active.kind != partKind {
		return nil, fmt.Errorf("the active document %q is of the type %s: expected a part", d.active.name, d.active.kind)
	}
	return d.active, nil
}
