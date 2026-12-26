// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
)

const missingEntryLog = `streamLine streams write:
--> FOAM FATAL IO ERROR: (openfoam-2512)
Entry 'axis' not found in dictionary "/work/system/planeB/functions/streams/seedSampleSet"


file: system/planeB/functions/streams/seedSampleSet at line 4.

    From bool Foam::dictionary::readEntry(const Foam::word&, T&)
End
`

// Lines of a parallel v2512 run: the header of rank 3 has no prefix.
const rankPrefixLog = `[3] [0] 
[0] 
[0] --> FOAM FATAL ERROR: (openfoam-2512)
[0] Cannot find scalar/vector field p
Valid scalar fields: ()
[0] 
[0] 
[0]     From Foam::functionObjects::streamLineBase::initInterpolations()
[0]     in file [1] 
[1] 
[1] --> FOAM FATAL ERROR: (openfoam-2512)
[1] Cannot find scalar/vector field p
Valid scalar fields: ()
[1] 
[1]     From Foam::functionObjects::streamLineBase::initInterpolations()
FOAM parallel run exiting
`

func findFatal(t *testing.T, log string) foamlog.Fatal {
	t.Helper()
	got, err := foamlog.FindFatal(strings.NewReader(log))
	if err != nil || got == nil {
		t.Fatalf("got %v, %v; want a fatal block", got, err)
	}
	return *got
}

func testdata(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestFatalBlockInALogThatEndsNormally(t *testing.T) {
	got := findFatal(t, missingEntryLog)
	if got.Kind != "FATAL IO ERROR" || got.File != "system/planeB/functions/streams/seedSampleSet" ||
		got.Line != 4 || !strings.HasPrefix(got.Message, "Entry 'axis' not found") {
		t.Fatalf("got %+v", got)
	}
}

func TestFatalBlockWithRankPrefix(t *testing.T) {
	got := findFatal(t, rankPrefixLog)
	want := foamlog.Fatal{Kind: "FATAL ERROR", Message: "Cannot find scalar/vector field p\nValid scalar fields: ()"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestFatalBlockOfTheRankThatNamesTheFile(t *testing.T) {
	cases := map[string]foamlog.Fatal{
		"fatal-ranks-interleaved.log": {Kind: "FATAL IO ERROR", File: "constant/transportProperties", Line: 8,
			Message: `Entry 'nu' not found in dictionary "/work/constant/transportProperties"`},
		"fatal-ranks-stream.log": {Kind: "FATAL IO ERROR", File: "system/fvSolution/SIMPLE/residualControl/p", Line: 29,
			Message: "Wrong token type - expected scalar value, found on line 29: word 'x1e-05'"},
	}
	for name, want := range cases {
		if got := findFatal(t, testdata(t, name)); got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
}

func TestFatalMessageKeepsItsEmptyLinesAndCutsALongList(t *testing.T) {
	log := "--> FOAM FATAL ERROR: (openfoam-2512)\nUnknown type x\n\nValid types :\n\n45\n(\n"
	for i := range 45 {
		log += fmt.Sprintf("type%02d\n", i)
	}
	got := findFatal(t, log+")\n\n    From here\n").Message
	if !strings.HasPrefix(got, "Unknown type x\n\nValid types :\n\n45\n(\ntype00\n") ||
		!strings.HasSuffix(got, "type39\n... 5 lines cut\n)") {
		t.Fatalf("got %q", got)
	}
}

func TestFatalBlockAtTheEndOfACutLog(t *testing.T) {
	got := findFatal(t, "--> FOAM FATAL ERROR: (openfoam-2512)\n"+strings.Repeat("more\n", 500))
	if lines := strings.Count(got.Message, "\n") + 1; lines > 101 || !strings.HasSuffix(got.Message, "400 lines cut") {
		t.Fatalf("got %d lines: %q", lines, got.Message)
	}
}

func TestOnlyTheFirstFailureCounts(t *testing.T) {
	log := "--> FOAM FATAL ERROR: (openfoam-2512)\nfirst\n    From a\nTime = 2\n" +
		"--> FOAM FATAL IO ERROR: (openfoam-2512)\nsecond\nfile: system/x at line 3.\n"
	if got := findFatal(t, log); got.Message != "first" || got.File != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestLogWithoutFatalBlock(t *testing.T) {
	got, err := foamlog.FindFatal(strings.NewReader("--> FOAM Warning : \n    From x\nEnd\n"))
	if got != nil || err != nil {
		t.Fatalf("got %+v, %v; want nothing", got, err)
	}
}

// A v2512 run without its processor folders gives a block without "From".
func TestFatalBlockWithoutFrom(t *testing.T) {
	log := "[0] --> FOAM FATAL ERROR: (openfoam-2512)\n[0] cannot open case directory\n[0] \n[0] \n" +
		"FOAM parallel run exiting\n[0] \n----------------------------------------\nMPI_ABORT was invoked on rank 0\n"
	if got := findFatal(t, log); got.Message != "cannot open case directory" {
		t.Fatalf("got %+v", got)
	}
}

func TestFileLineWithoutALineNumber(t *testing.T) {
	for _, tail := range []string{" at line [2] ", " from line [2]", " at line"} {
		log := "[0] --> FOAM FATAL IO ERROR: (openfoam-2512)\n[0] bad\n[0] file: system/fvSolution/SIMPLE" + tail + "\n"
		if got := findFatal(t, log); got.File != "system/fvSolution/SIMPLE" || got.Line != 0 {
			t.Errorf("%q: got %+v", tail, got)
		}
	}
}

func TestLineOfAnyLength(t *testing.T) {
	log := strings.Repeat("x", 3<<20) + "\n" + missingEntryLog
	if got := findFatal(t, log); got.Line != 4 {
		t.Fatalf("got %+v", got)
	}
}
