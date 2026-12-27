// SPDX-License-Identifier: GPL-3.0-or-later

package study

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
)

// EnvelopeFormat is the newest study format that this package reads. After the first release, each
// new field of a study needs a new number, for the reason in the comment of studybook.Format.
const EnvelopeFormat = 1

// NewerFormatError is for a study, or for a text with studies, that a newer Flow wrote. The caller
// must not write over it: this Flow does not know what it would lose.
type NewerFormatError struct{ Found, Supported int }

// Error names both formats.
//
//	message := study.NewerFormatError{Found: 2, Supported: 1}.Error()
func (e NewerFormatError) Error() string {
	return fmt.Sprintf("format %d: expected format %d or less, a newer Flow wrote this text", e.Found, e.Supported)
}

// Encode returns the JSON form of a study. Equal studies give equal bytes.
//
//	raw, err := study.Encode(s)
func Encode(s Study) ([]byte, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("encode study %q: %w: expected finite numbers", s.ID, err)
	}
	return raw, nil
}

// Decode reads the JSON form of a study. It refuses unknown fields and formats
// that it does not know. The error for a newer format is a NewerFormatError.
//
//	s, err := study.Decode(raw)
func Decode(raw []byte) (Study, error) {
	if err := checkFormat(raw); err != nil {
		return Study{}, err
	}
	var s Study
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&s); err != nil {
		return Study{}, fmt.Errorf("decode study: %w: expected a study of format %d", err, EnvelopeFormat)
	}
	if err := checkPatchIDs(s); err != nil {
		return Study{}, fmt.Errorf("decode study: %w", err)
	}
	return s, nil
}

// checkFormat reads the format before the fields, because a newer format can
// have fields that this package does not know.
func checkFormat(raw []byte) error {
	var envelope struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("decode study: %w: expected one JSON object", err)
	}
	if envelope.Format > EnvelopeFormat {
		return fmt.Errorf("decode study: %w", NewerFormatError{Found: envelope.Format, Supported: EnvelopeFormat})
	}
	if envelope.Format < 1 {
		return fmt.Errorf("decode study: format %d: expected format %d", envelope.Format, EnvelopeFormat)
	}
	return nil
}

// checkPatchIDs refuses a study that would give one patch ID a second time.
func checkPatchIDs(s Study) error {
	if s.NextFace < 0 || s.NextLid < 0 {
		return fmt.Errorf("counters nextFace %d and nextLid %d: expected 0 or more", s.NextFace, s.NextLid)
	}
	for _, b := range s.Faces {
		if err := checkListedID(s, b.Patch, 'F', "faces"); err != nil {
			return err
		}
	}
	for _, o := range s.Openings {
		if err := checkListedID(s, o.Patch, 'L', "openings"); err != nil {
			return err
		}
	}
	return checkReferredIDs(s)
}

func checkListedID(s Study, id PatchID, prefix byte, list string) error {
	got, number, ok := parsePatchID(id)
	if !ok || got != prefix {
		return fmt.Errorf("patch ID %q in %s: expected the form %c0001", id, list, prefix)
	}
	return checkCounter(s, id, got, number)
}

// checkReferredIDs covers the conditions of removed openings and local mesh sizes:
// a new patch must not get their ID. Check reports a patch that is not an ID.
func checkReferredIDs(s Study) error {
	for _, c := range s.Conditions {
		if err := checkReferredPatch(s, c.Patch); err != nil {
			return err
		}
	}
	for _, ls := range s.Mesh.LocalSizes {
		for _, patch := range ls.Patches {
			if err := checkReferredPatch(s, patch); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkReferredPatch(s Study, patch PatchID) error {
	prefix, number, ok := parsePatchID(patch)
	if !ok {
		return nil
	}
	return checkCounter(s, patch, prefix, number)
}

// parsePatchID splits an ID of the form F%04d or L%04d.
func parsePatchID(id PatchID) (prefix byte, number int, ok bool) {
	if len(id) < 2 || (id[0] != 'F' && id[0] != 'L') {
		return 0, 0, false
	}
	number, err := strconv.Atoi(string(id[1:]))
	canonical := err == nil && number > 0 && PatchID(fmt.Sprintf("%c%04d", id[0], number)) == id
	return id[0], number, canonical
}

func checkCounter(s Study, id PatchID, prefix byte, number int) error {
	counter, name := s.NextFace, "nextFace"
	if prefix == 'L' {
		counter, name = s.NextLid, "nextLid"
	}
	if number > counter {
		return fmt.Errorf("patch ID %q is above the counter %s %d: expected %s %d or more",
			id, name, counter, name, number)
	}
	return nil
}

func isUsedPatch(s Study, patch PatchID) bool {
	if slices.ContainsFunc(s.Conditions, func(c Condition) bool { return c.Patch == patch }) {
		return true
	}
	return slices.ContainsFunc(s.Mesh.LocalSizes, func(ls LocalMeshSize) bool {
		return slices.Contains(ls.Patches, patch)
	})
}

// Digest returns the SHA-256 in hex of the encoded study without its name and without the
// patch IDs of the default walls. They do not change the flow, so a result stays valid after a
// new name, and after a run gave the walls their IDs. A study that cannot be encoded has no
// digest and gives "".
//
//	stale := s.Digest() != reportDigest
func (s Study) Digest() string {
	s.Name, s.NextFace = "", 0
	s.Faces = slices.DeleteFunc(slices.Clone(s.Faces), func(b PatchBinding) bool { return !isUsedPatch(s, b.Patch) })
	raw, err := Encode(s)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
