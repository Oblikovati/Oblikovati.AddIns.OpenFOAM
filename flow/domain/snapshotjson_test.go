// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"bytes"
	"math"
	"reflect"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
)

func TestSnapshotRoundTrip(t *testing.T) {
	want := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16)
	var file bytes.Buffer
	if err := domain.WriteSnapshot(&file, want); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(file.String(), `{"format":1,"unit":"m",`) {
		t.Fatalf("got %.40q, want the format and the unit first", file.String())
	}
	got, err := domain.ReadSnapshot(&file)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v and a different snapshot: %t", err, !reflect.DeepEqual(got, want))
	}
}

func TestSnapshotKeepsTheAxis(t *testing.T) {
	want := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16)
	want.Faces[0].Axis = &domain.Axis{Origin: domain.Point{0.05, 0, -0.001}, Direction: domain.Point{-1, 0, 0.5}}
	var file bytes.Buffer
	if err := domain.WriteSnapshot(&file, want); err != nil {
		t.Fatal(err)
	}
	if text := file.String(); strings.Count(text, `"axis":{"origin":[0.05,0,-0.001],"direction":[-1,0,0.5]}`) != 1 || strings.Count(text, "axis") != 1 {
		t.Fatalf("got a file with %d axes, want one for the bore", strings.Count(text, "axis"))
	}
	got, err := domain.ReadSnapshot(&file)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v and a different snapshot: %t", err, !reflect.DeepEqual(got, want))
	}
}

func TestReadSnapshotRefusesAWrongAxis(t *testing.T) {
	for axis, message := range map[string]string{
		`{"origin":[0,0],"direction":[1,0,0]}`:                "origin of the axis has 2",
		`{"direction":[1,0,0]}`:                               "origin of the axis has 0",
		`{"origin":[0,0,0],"direction":[1,null,0]}`:           "direction of the axis has 3",
		`{"origin":[0,0,0],"direction":[0,0,0]}`:              "[0 0 0]",
		`{"origin":[0,0,0],"direction":[1,0,0],"radius":0.1}`: "radius",
	} {
		_, err := domain.ReadSnapshot(strings.NewReader(strings.Replace(oneFace, `"key":"f",`, `"key":"f","axis":`+axis+",", 1)))
		if err == nil || !strings.Contains(err.Error(), message) || !strings.Contains(err.Error(), "expected") {
			t.Errorf("%s: got %v, want an error with %q and the expected form", axis, err, message)
		}
	}
}

// oneFace is a correct snapshot file. Each case below damages one part of it.
const oneFace = `{"format":1,"unit":"m","bodyKey":"b","faces":[{"key":"f","vertices":[[0,0,0],[1,0,0],[0,1,0]],"triangles":[[0,1,2]]}]}`

func TestReadSnapshotIsStrict(t *testing.T) {
	face := `{"key":"f","vertices":[[0,0,0],[1,0,0],[0,1,0]],"triangles":[[0,1,2]]}`
	cases := map[string]struct{ old, new, message string }{
		"unknown field":     {`"unit":"m",`, `"unit":"m","colour":1,`, "colour"},
		"no format":         {`"format":1,`, "", "format 0"},
		"newer format":      {`"format":1`, `"format":2`, "format 2"},
		"no unit":           {`"unit":"m",`, "", `unit ""`},
		"centimetres":       {`"unit":"m"`, `"unit":"cm"`, `unit "cm"`},
		"no body key":       {`"bodyKey":"b",`, "", "body key"},
		"no faces":          {face, "", "0 faces"},
		"more content":      {`]}]}`, `]}]} {}`, "after"},
		"short point":       {`[1,0,0]`, `[1,0]`, "vertex 1"},
		"long point":        {`[1,0,0]`, `[1,0,0,7]`, "vertex 1"},
		"missing number":    {`[1,0,0]`, `[1,null,0]`, "vertex 1"},
		"too large":         {`[1,0,0]`, `[1e999,0,0]`, "1e999"},
		"not a number":      {`[1,0,0]`, `[NaN,0,0]`, "'N'"},
		"index high":        {`[0,1,2]`, `[0,1,3]`, "[0 1 3]"},
		"index low":         {`[0,1,2]`, `[-1,1,2]`, "[-1 1 2]"},
		"short triangle":    {`[0,1,2]`, `[0,1]`, "triangle 0"},
		"missing index":     {`[0,1,2]`, `[0,1,null]`, "triangle 0"},
		"no triangles":      {`[[0,1,2]]`, `[]`, "no triangles"},
		"empty face key":    {`"key":"f"`, `"key":""`, "face 0"},
		"duplicate face":    {face, face + "," + face, `"f"`},
		"unknown in a face": {`"key":"f",`, `"key":"f","area":2,`, "area"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := domain.ReadSnapshot(strings.NewReader(strings.Replace(oneFace, c.old, c.new, 1)))
			if err == nil || !strings.Contains(err.Error(), c.message) || !strings.Contains(err.Error(), "expected") {
				t.Fatalf("got %v, want an error with %q and the expected form", err, c.message)
			}
		})
	}
	if _, err := domain.ReadSnapshot(strings.NewReader(oneFace + "\n")); err != nil {
		t.Fatalf("got %v for the correct file", err)
	}
}

func TestWriteSnapshotRefusesWhatItCannotRead(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 8)
	snap.Faces[0].Vertices[0][1] = math.NaN()
	var file bytes.Buffer
	err := domain.WriteSnapshot(&file, snap)
	if err == nil || !strings.Contains(err.Error(), "NaN") || file.Len() != 0 {
		t.Fatalf("got %v and %d bytes, want a refusal that names NaN", err, file.Len())
	}
}
