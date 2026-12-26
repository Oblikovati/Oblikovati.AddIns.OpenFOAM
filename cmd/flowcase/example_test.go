// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// updateExample writes the example files of the README again:
// go test ./cmd/flowcase -run Example -update
var updateExample = flag.Bool("update", false, "write the example files in docs/examples")

const exampleFolder = "../../docs/examples/pipe"

// The README tells the user to start from these files. They come from the pipe
// of the tests, so that they cannot become old.
func TestExampleFilesOfTheReadmeAreThoseOfTheTestPipe(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	encoded, err := study.Encode(flowtest.PipeStudy(snap))
	if err != nil {
		t.Fatal(err)
	}
	var snapshot bytes.Buffer
	if err := domain.WriteSnapshot(&snapshot, snap); err != nil {
		t.Fatal(err)
	}
	matchExample(t, "study.json", append(encoded, '\n'))
	matchExample(t, "snapshot.json", snapshot.Bytes())
}

func matchExample(t *testing.T, name string, want []byte) {
	t.Helper()
	path := filepath.Join(exampleFolder, name)
	if *updateExample {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s is different from the pipe of the tests (%v); read the change, then run the test with -update", path, err)
	}
}

func TestExampleFilesPassTheCheckAndTheExport(t *testing.T) {
	b := newBench(t)
	studyFile := filepath.Join(exampleFolder, "study.json")
	b.expect(t, 0, `{"findings":[]}`, "", "check", studyFile)
	out := filepath.Join(b.directory, "case")
	b.expect(t, 0, `"folder":`, "", "export", studyFile, filepath.Join(exampleFolder, "snapshot.json"), out)
}
