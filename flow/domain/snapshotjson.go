// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// SnapshotFormat is the format of the snapshot files that this package reads
// and writes. The lengths in such a file are in metres, as in Snapshot, and the
// file names this unit, so that centimetres of the host cannot be read as metres.
const SnapshotFormat = 1

const snapshotUnit = "m"

type snapshotFile struct {
	Format  int            `json:"format"`
	Unit    string         `json:"unit"`
	BodyKey string         `json:"bodyKey"`
	Faces   []snapshotFace `json:"faces"`
}

// snapshotFace has lists of pointers, so that a number that is absent is not
// read as 0.
type snapshotFace struct {
	Key       string        `json:"key"`
	Axis      *snapshotAxis `json:"axis,omitempty"`
	Vertices  [][]*float64  `json:"vertices"`
	Triangles [][]*int      `json:"triangles"`
}

type snapshotAxis struct {
	Origin    []*float64 `json:"origin"`
	Direction []*float64 `json:"direction"`
}

// WriteSnapshot writes the JSON form of a snapshot. It writes nothing for a
// snapshot that ReadSnapshot would refuse.
//
//	err := domain.WriteSnapshot(file, snap)
func WriteSnapshot(w io.Writer, snap Snapshot) error {
	if err := checkSnapshot(snap); err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}
	file := snapshotFile{Format: SnapshotFormat, Unit: snapshotUnit, BodyKey: snap.BodyKey}
	for _, f := range snap.Faces {
		face := snapshotFace{Key: f.Key, Axis: axisForFile(f.Axis)}
		for _, v := range f.Vertices {
			face.Vertices = append(face.Vertices, pointers([3]float64(v)))
		}
		for _, t := range f.Triangles {
			face.Triangles = append(face.Triangles, pointers(t))
		}
		file.Faces = append(file.Faces, face)
	}
	if err := json.NewEncoder(w).Encode(file); err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}
	return nil
}

// ReadSnapshot reads the JSON form of a snapshot. It refuses unknown fields,
// other formats and units, content after the value, and facets that are not
// complete.
//
//	snap, err := domain.ReadSnapshot(file)
func ReadSnapshot(r io.Reader) (Snapshot, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read snapshot: %w: expected a readable file", err)
	}
	file, err := decodeSnapshot(raw)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read snapshot: %w", err)
	}
	snap, err := file.snapshot()
	if err == nil {
		err = checkSnapshot(snap)
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("read snapshot: %w", err)
	}
	return snap, nil
}

// decodeSnapshot reads the format first, because a newer format can have fields
// that this package does not know. That read also refuses content after the
// value.
func decodeSnapshot(raw []byte) (snapshotFile, error) {
	var envelope struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return snapshotFile{}, fmt.Errorf("%w: expected one JSON object", err)
	}
	if envelope.Format != SnapshotFormat {
		return snapshotFile{}, fmt.Errorf("format %d: expected format %d", envelope.Format, SnapshotFormat)
	}
	var file snapshotFile
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return snapshotFile{}, fmt.Errorf("%w: expected a snapshot of format %d", err, SnapshotFormat)
	}
	if file.Unit != snapshotUnit {
		return snapshotFile{}, fmt.Errorf("unit %q: expected %q, the metre", file.Unit, snapshotUnit)
	}
	return file, nil
}

func (file snapshotFile) snapshot() (Snapshot, error) {
	snap := Snapshot{BodyKey: file.BodyKey, Faces: make([]Face, len(file.Faces))}
	for i, f := range file.Faces {
		face, err := f.face()
		if err != nil {
			return Snapshot{}, fmt.Errorf("face %q: %w", f.Key, err)
		}
		snap.Faces[i] = face
	}
	return snap, nil
}

func (f snapshotFace) face() (Face, error) {
	axis, err := f.Axis.axis()
	if err != nil {
		return Face{}, err
	}
	face := Face{Key: f.Key, Vertices: make([]Point, len(f.Vertices)), Triangles: make([][3]int, len(f.Triangles)), Axis: axis}
	for i, listed := range f.Vertices {
		v, complete := triple(listed)
		if !complete {
			return Face{}, fmt.Errorf("vertex %d has %d entries, expected 3 numbers", i, len(listed))
		}
		face.Vertices[i] = v
	}
	for i, listed := range f.Triangles {
		t, complete := triple(listed)
		if !complete {
			return Face{}, fmt.Errorf("triangle %d has %d entries, expected 3 vertex indices", i, len(listed))
		}
		face.Triangles[i] = t
	}
	return face, nil
}

func axisForFile(a *Axis) *snapshotAxis {
	if a == nil {
		return nil
	}
	return &snapshotAxis{Origin: pointers([3]float64(a.Origin)), Direction: pointers([3]float64(a.Direction))}
}

func (a *snapshotAxis) axis() (*Axis, error) {
	if a == nil {
		return nil, nil
	}
	origin, complete := triple(a.Origin)
	if !complete {
		return nil, fmt.Errorf("the origin of the axis has %d entries, expected 3 numbers", len(a.Origin))
	}
	direction, complete := triple(a.Direction)
	if !complete {
		return nil, fmt.Errorf("the direction of the axis has %d entries, expected 3 numbers", len(a.Direction))
	}
	return &Axis{Origin: origin, Direction: direction}, nil
}

// checkSnapshot is the rule for the reader and the writer.
func checkSnapshot(snap Snapshot) error {
	if snap.BodyKey == "" {
		return errors.New("the body key is empty, expected the key of the body")
	}
	if len(snap.Faces) == 0 {
		return errors.New("the snapshot has 0 faces, expected 1 or more")
	}
	for i, f := range snap.Faces {
		if f.Key == "" {
			return fmt.Errorf("face %d has the key %q, expected the key of the face", i, f.Key)
		}
		if err := f.checkWithAxis(); err != nil {
			return fmt.Errorf("face %q: %w", f.Key, err)
		}
	}
	_, err := facesByKey(snap)
	return err
}

func (f Face) checkWithAxis() error {
	if err := f.check(); err != nil || f.Axis == nil {
		return err
	}
	return f.Axis.check()
}

func pointers[T float64 | int](values [3]T) []*T {
	return []*T{&values[0], &values[1], &values[2]}
}

// triple is false for a list without 3 entries, or with a null.
func triple[T float64 | int](listed []*T) (values [3]T, complete bool) {
	if len(listed) != len(values) {
		return values, false
	}
	for i, value := range listed {
		if value == nil {
			return values, false
		}
		values[i] = *value
	}
	return values, true
}
