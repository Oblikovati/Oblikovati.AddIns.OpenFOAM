// SPDX-License-Identifier: GPL-3.0-or-later

package hostlink

import (
	"fmt"
	"slices"

	"oblikovati.org/api/types"
)

// The interest record that holds the studies of a document.
const (
	InterestClient = "com.oblikovati.flow"
	InterestName   = "studies"
	recordVersion  = 1
)

// LoadBook gives the text that SaveBook stored in a document, and false when there is none.
//
//	raw, found, err := link.LoadBook(document.ID)
func (l Link) LoadBook(document uint64) (raw string, found bool, err error) {
	listed, err := l.host.Documents().Interests(document)
	if err != nil {
		return "", false, fmt.Errorf("read the studies of document %d: %w", document, err)
	}
	records := slices.DeleteFunc(listed.Interests, func(r types.DocumentInterestRecord) bool {
		return r.ClientID != InterestClient || r.Name != InterestName
	})
	if len(records) > 1 {
		return "", false, fmt.Errorf("document %d has %d records of %q with the name %q, expected 1", document, len(records), InterestClient, InterestName)
	}
	if len(records) == 0 {
		return "", false, nil
	}
	return records[0].ClientData, true, nil
}

// SaveBook stores a text in a document in place of the one before. The document keeps it
// when the user saves the file. The host stores attributes only for the session, so the text
// is in an interest record. The host has one record for each pair of client and name, and a
// second record of a pair replaces the first one. One call is thus sufficient, and it is one
// undo step.
//
//	err := link.SaveBook(document.ID, raw)
func (l Link) SaveBook(document uint64, raw string) error {
	_, err := l.host.Documents().AddInterest(document, types.DocumentInterestRecord{
		ClientID: InterestClient, Name: InterestName, InterestType: types.Interested,
		DataVersion: recordVersion, ClientData: raw,
	})
	if err != nil {
		return fmt.Errorf("store the studies in document %d: %w", document, err)
	}
	return nil
}
