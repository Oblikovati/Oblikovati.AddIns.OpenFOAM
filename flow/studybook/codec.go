// SPDX-License-Identifier: GPL-3.0-or-later

package studybook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"oblikovati.org/flow/flow/study"
)

// maxBytes is far above each correct book, and limits the work for a bad text.
const maxBytes = 16 << 20

type storedBook struct {
	Format  int           `json:"format"`
	Entries []storedEntry `json:"entries,omitempty"`
}

// storedEntry has the study in the form of package study.
type storedEntry struct {
	Study   json.RawMessage `json:"study"`
	BodyKey string          `json:"bodyKey"`
	Fluid   FluidChoice     `json:"fluid"`
	Views   Views           `json:"views,omitzero"`
	Run     *RunSummary     `json:"run,omitempty"`
}

// Encode returns the text of a book in the present format. Equal books give equal
// text.
//
//	raw, err := studybook.Encode(book)
func Encode(b Book) (string, error) {
	if err := checkIDs(b); err != nil {
		return "", fmt.Errorf("encode study book: %w", err)
	}
	stored, err := toStored(b)
	if err != nil {
		return "", fmt.Errorf("encode study book: %w", err)
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return "", fmt.Errorf("encode study book: %w: expected finite numbers", err)
	}
	if err := checkSize(len(raw)); err != nil {
		return "", fmt.Errorf("encode study book: %w", err)
	}
	return string(raw), nil
}

// Decode reads the text of a book. An empty text is an empty book. It refuses
// unknown fields, equal study IDs, content after the book, and newer formats. The error for a
// newer format of the book, or of a study in it, is a study.NewerFormatError.
//
//	book, err := studybook.Decode(raw)
func Decode(raw string) (Book, error) {
	if raw == "" {
		return Book{Format: Format}, nil
	}
	b, err := decodeText(raw)
	if err != nil {
		return Book{}, err
	}
	if err := checkIDs(b); err != nil {
		return Book{}, fmt.Errorf("decode study book: %w", err)
	}
	return b, nil
}

func decodeText(raw string) (Book, error) {
	if err := checkSize(len(raw)); err != nil {
		return Book{}, fmt.Errorf("decode study book: %w", err)
	}
	if err := checkFormat([]byte(raw)); err != nil {
		return Book{}, err
	}
	var stored storedBook
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&stored); err != nil {
		return Book{}, fmt.Errorf("decode study book: %w: expected a book of format %d", err, Format)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Book{}, errors.New("decode study book: content after the book: expected one JSON object")
	}
	return fromStored(stored)
}

func checkSize(size int) error {
	if size > maxBytes {
		return fmt.Errorf("the text has %d bytes: expected %d or less", size, maxBytes)
	}
	return nil
}

// checkFormat reads the format before the fields, because a newer format can have
// fields that this package does not know.
func checkFormat(raw []byte) error {
	var envelope struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("decode study book: %w: expected one JSON object", err)
	}
	if envelope.Format > Format {
		return fmt.Errorf("decode study book: %w", study.NewerFormatError{Found: envelope.Format, Supported: Format})
	}
	if envelope.Format < 1 {
		return fmt.Errorf("decode study book: format %d: expected format %d", envelope.Format, Format)
	}
	return checkStudyFormats(raw)
}

// checkStudyFormats looks for a study of a newer Flow before each other fault. Such a Flow can also
// add a field to the entry, and a damaged entry can be before the study. In both cases, the two
// format numbers tell the user more than the name of a field.
func checkStudyFormats(raw []byte) error {
	var envelope struct {
		Entries []struct {
			Study struct {
				Format int `json:"format"`
			} `json:"study"`
		} `json:"entries"`
	}
	_ = json.Unmarshal(raw, &envelope) // it reads what has the correct form, and the strict decoder tells the faults
	for i, e := range envelope.Entries {
		if e.Study.Format > study.EnvelopeFormat {
			return fmt.Errorf("decode study book: entry %d: %w", i, study.NewerFormatError{Found: e.Study.Format, Supported: study.EnvelopeFormat})
		}
	}
	return nil
}

func checkIDs(b Book) error {
	seen := make(map[string]bool, len(b.Entries))
	for _, e := range b.Entries {
		if seen[e.Study.ID] {
			return fmt.Errorf("study ID %q is in two entries: expected each ID one time", e.Study.ID)
		}
		seen[e.Study.ID] = true
	}
	return nil
}

func toStored(b Book) (storedBook, error) {
	stored := storedBook{Format: Format}
	for _, e := range b.Entries {
		raw, err := study.Encode(e.Study)
		if err != nil {
			return storedBook{}, err
		}
		stored.Entries = append(stored.Entries, storedEntry{Study: raw, BodyKey: e.BodyKey, Fluid: e.Fluid, Views: e.Views, Run: e.Run})
	}
	return stored, nil
}

func fromStored(stored storedBook) (Book, error) {
	b := Book{Format: stored.Format}
	for i, e := range stored.Entries {
		s, err := study.Decode(e.Study)
		if err != nil {
			return Book{}, fmt.Errorf("decode study book: entry %d: %w", i, err)
		}
		b.Entries = append(b.Entries, Entry{Study: s, BodyKey: e.BodyKey, Fluid: e.Fluid, Views: e.Views, Run: e.Run})
	}
	return b, nil
}
