// SPDX-License-Identifier: GPL-3.0-or-later

package study

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// EnvelopeFormat is the newest study format that this package reads.
const EnvelopeFormat = 1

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
// that it does not know.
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
	if envelope.Format < 1 || envelope.Format > EnvelopeFormat {
		return fmt.Errorf("decode study: format %d: expected format %d", envelope.Format, EnvelopeFormat)
	}
	return nil
}

// Digest returns the SHA-256 of the encoded study in hex. A study that cannot
// be encoded has no digest and gives "".
//
//	stale := s.Digest() != reportDigest
func (s Study) Digest() string {
	raw, err := Encode(s)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
