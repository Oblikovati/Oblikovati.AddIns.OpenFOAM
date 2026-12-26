// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

const (
	midPlane = "mid:0.05,0,0:1,0,0"
	jetLines = "jet:L0001:40"
)

// newSolvedBench has the result of the usual pipe with an outlet at 2 bar.
func newSolvedBench(t *testing.T) *bench {
	t.Helper()
	b := newBench(t)
	s := flowtest.PipeStudy(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
	s.Conditions[1].Value = study.Quantity{Value: 2, Unit: "bar"}
	b.study = b.writeStudy(t, s)
	b.expect(t, 0, `"outcome":"Complete"`, "", "run", b.study, b.snapshot)
	return b
}

func TestSampleGivesValuesInUnitsOfTheStudy(t *testing.T) {
	b := newSolvedBench(t)
	b.expect(t, 0, "", "Sample", "sample", b.study, "-plane", midPlane, "-streamlines", jetLines)
	var got sampleResult
	if err := json.Unmarshal(b.stdout.Bytes(), &got); err != nil || len(got.Planes) != 1 || len(got.Streamlines) != 1 {
		t.Fatalf("got %s and the error %v, want one plane and one set of streamlines", b.stdout.String(), err)
	}
	plane, lines := got.Planes[0], got.Streamlines[0]
	near := func(got, want float64) bool { return math.Abs(got-want) <= 1e-9*want }
	for name, pair := range map[string][2]float64{
		"mean pressure": {plane.MeanPressurePa, 2e5 + flowtest.PipeInletPressure/2*998.2},
		"area":          {plane.AreaM2, flowtest.PipePlaneArea},
		"largest speed": {plane.MaxSpeedMS, flowtest.PipePlaneSpeed},
		"mean speed":    {plane.MeanSpeedMS, flowtest.PipePlaneSpeed / 3},
		"longest line":  {lines.LongestM, flowtest.PipeLineLength},
	} {
		if !near(pair[0], pair[1]) {
			t.Errorf("%s: got %.12g, want %.12g", name, pair[0], pair[1])
		}
	}
	if plane.Name != "mid" || lines.Name != "jet" || lines.Lines != 1 {
		t.Errorf("got %+v and %+v, want mid, and jet with one line that has a length", plane, lines)
	}
	for _, file := range []string{plane.File, lines.File} {
		if _, err := os.Stat(filepath.Join(got.CaseFolder, file)); err != nil {
			t.Error(err)
		}
	}
}

// The names are a contract for scripts, and a request without lines has an empty list.
func TestSampleJSONNames(t *testing.T) {
	b := newSolvedBench(t)
	b.expect(t, 0, `"outcome":"Complete","planes":[{"name":"mid","file":"postProcessing/flowSample_`, "", "sample", "-plane="+midPlane, b.study)
	for _, name := range []string{`"caseFolder":`, `"areaM2":`, `"meanPressurePa":`, `"meanSpeedMS":`, `"maxSpeedMS":`, `"streamlines":[]`} {
		if !strings.Contains(b.stdout.String(), name) {
			t.Errorf("got %s, want one with %s", b.stdout.String(), name)
		}
	}
	b.expect(t, 0, `"planes":[],"streamlines":[{"name":"jet","file":"postProcessing/sets/flowSample_`, "", "sample", b.study, "-streamlines", jetLines)
	for _, name := range []string{`"lines":1`, `"longestM":`} {
		if !strings.Contains(b.stdout.String(), name) {
			t.Errorf("got %s, want one with %s", b.stdout.String(), name)
		}
	}
}

func TestSampleTakesMoreThanOnePlane(t *testing.T) {
	b := newSolvedBench(t)
	b.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{"a", "b"}, nil, nil)
	b.expect(t, 0, `"name":"b"`, "", "sample", b.study, "-plane", "b:0.05,0,0:1,0,0", "-plane", "a:0.08,-1e-3,0:0,0,-2")
	raw, err := filepath.Glob(filepath.Join(b.store, "S1", "system", "flowSample_*"))
	if err != nil || len(raw) != 1 {
		t.Fatalf("got the requests %q and the error %v, want one", raw, err)
	}
	text, err := os.ReadFile(raw[0])
	if err != nil || !strings.Contains(string(text), "point (0.08 -0.001 0);") || !strings.Contains(string(text), "normal (0 0 -1);") {
		t.Errorf("got the error %v and the request %s", err, text)
	}
}

func TestSampleTakesALimitedPlane(t *testing.T) {
	b := newSolvedBench(t)
	b.expect(t, 0, `"name":"mid"`, "", "sample", b.study, "-plane", "mid:0.04,0,0:1,0,0:0.04")
	raw, err := filepath.Glob(filepath.Join(b.store, "S1", "system", "flowSample_*"))
	if err != nil || len(raw) != 1 {
		t.Fatalf("got the requests %q and the error %v, want one", raw, err)
	}
	text, err := os.ReadFile(raw[0])
	if err != nil || !strings.Contains(string(text), "bounds (0.02 -0.02 -0.02) (0.06 0.02 0.02);") {
		t.Errorf("got the error %v and the request:\n%s", err, text)
	}
}

func TestSampleUsageErrors(t *testing.T) {
	b := newBench(t)
	for message, args := range map[string][]string{
		"expected 1 file":            {"sample", "-plane", midPlane},
		"NAME:X,Y,Z:NX,NY,NZ[:SIZE]": {"sample", b.study, "-plane", "mid:0.05,0,0"},
		"too many parts":             {"sample", b.study, "-plane", "mid:0.05,0,0:1,0,0:0.04:extra"},
		"3 numbers":                  {"sample", b.study, "-plane", "mid:0.05,0:1,0,0"},
		`"x"`:                        {"sample", b.study, "-plane", "mid:0.05,x,0:1,0,0"},
		`"big"`:                      {"sample", b.study, "-plane", "mid:0.05,0,0:1,0,0:big"},
		"NAME:PATCH:COUNT":           {"sample", b.study, "-streamlines", "jet:L0001"},
		"whole number":               {"sample", b.study, "-streamlines", "jet:L0001:4.5"},
		"not defined: -plane":        {"run", b.study, b.snapshot, "-plane", midPlane},
		"not defined: -ranks":        {"sample", b.study, "-ranks", "2"},
	} {
		want := message
		if message == "too many parts" {
			want = "NAME:X,Y,Z:NX,NY,NZ[:SIZE]"
		}
		b.expect(t, 2, "", want, args...)
		if b.stdout.Len() != 0 || !strings.Contains(b.stderr.String(), "usage:") {
			t.Errorf("%q: got stdout %q and stderr %q", args, b.stdout.String(), b.stderr.String())
		}
	}
	b.expect(t, 0, "", "flowcase sample <study.json>", "help")
}

func TestSampleRefusals(t *testing.T) {
	b := newBench(t)
	b.expect(t, 2, `"error":`, "S1", "sample", b.study, "-plane", midPlane)
	b.expect(t, 2, `"error":`, "study file", "sample", "/no/such/study.json", "-plane", midPlane)
	b = newSolvedBench(t)
	b.expect(t, 2, `"error":`, "0 planes", "sample", b.study)
	b.expect(t, 2, `"error":`, "NaN", "sample", b.study, "-plane", "mid:nan,0,0:1,0,0")
	b.expect(t, 2, `"error":`, "0.0001", "sample", b.study, "-plane", "mid:0.05,0,0:1,0,0:0.0001")
	b.expect(t, 2, `"error":`, "F0001", "sample", b.study, "-streamlines", "jet:F0001:4")
	b.expect(t, 2, "native 2612 ", "nothing", "sample", b.study, "-plane", midPlane, "-runtime", "nothing")
	b.expect(t, 2, `"error":`, "with space", "sample", b.study, "-plane", midPlane, "-store", filepath.Join(b.directory, "with space"))
}

// With a different density, the pressures of the old result would be wrong.
func TestSampleRefusesAStudyThatChangedAfterItsRun(t *testing.T) {
	b := newSolvedBench(t)
	s := flowtest.PipeStudy(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
	s.Fluid.DensityKgM3 = 850
	before := len(b.runner.Commands())
	b.expect(t, 2, `"error":`, "has changed after", "sample", b.writeStudy(t, s), "-plane", midPlane)
	if started := b.runner.Commands()[before:]; len(started) != 0 {
		t.Errorf("got the programs %q, want the refusal before the first one", started)
	}
}

func TestSampleRefusesAPlaneInAnOpening(t *testing.T) {
	b := newSolvedBench(t)
	b.expect(t, 2, `"error":`, "opening L0002", "sample", b.study, "-plane", "end:0.1,0,0:-3,0,0")
}

func TestSampleFaultsHaveTheCodeOfTheirOutcome(t *testing.T) {
	b := newSolvedBench(t)
	b.runner.Scripts["postProcess"] = flowtest.SampleScript(nil, nil, nil)
	b.expect(t, 6, `"error":`, `plane "mid"`, "sample", b.study, "-plane", midPlane)
	watches := b.watches
	b.runner.Scripts["postProcess"] = flowtest.Script{UntilCancel: true, AtStart: func(string) { b.signals <- syscall.SIGINT }}
	b.expect(t, 5, `"error":`, "the stop is in work", "sample", b.study, "-plane", midPlane)
	if b.watches != watches+1 {
		t.Errorf("got %d stop handlers for one sample, want 1", b.watches-watches)
	}
}

// A script that reads only the exit code must not take these samples as final.
func TestSampleHasTheCodeOfTheLastRun(t *testing.T) {
	b := newBench(t)
	b.solverScript(flowtest.SolverLog(false), nil)
	b.expect(t, 3, "", "", "run", b.study, b.snapshot)
	b.expect(t, 3, `"outcome":"NotConverged","planes":[{"name":"mid"`, "the last run is NotConverged", "sample", b.study, "-plane", midPlane)
	b.interruptSolve()
	b.expect(t, 5, "", "", "run", b.study, b.snapshot)
	b.expect(t, 5, `"outcome":"Stopped","planes":[{"name":"mid"`, "the last run is Stopped", "sample", b.study, "-plane", midPlane)
}

// replaceSamples lets postProcess write a text into its files with a name below
// postProcessing.
func (b *bench) replaceSamples(t *testing.T, pattern, text string) {
	script := b.runner.Scripts["postProcess"]
	write := script.BeforeEnd
	script.BeforeEnd = func(caseFolder string) {
		write(caseFolder)
		files, _ := filepath.Glob(filepath.Join(caseFolder, "postProcessing", filepath.FromSlash(pattern)))
		for _, file := range files {
			if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
				t.Error(err)
			}
		}
	}
	b.runner.Scripts["postProcess"] = script
}

// A finite pressure can be too large for a number in Pa. The code of the last run would
// then tell that the samples exist.
func TestSampleWithAnEndlessPressureIsAFault(t *testing.T) {
	half := flowtest.PipeInletPressure / 2
	for pressures, message := range map[string]string{"inf 0 0": "finite", "1e307 1e307 1e307": "mean pressure +Inf Pa"} {
		b := newSolvedBench(t)
		b.replaceSamples(t, "flowSample_*/87/*.vtp", strings.Replace(flowtest.PlaneFile(), fmt.Sprint(half, half, half), pressures, 1))
		b.expect(t, 6, `"error":`, message, "sample", b.study, "-plane", midPlane)
	}
}

func TestSampleTellsOfLinesThatCanBeCut(t *testing.T) {
	b := newSolvedBench(t)
	b.expect(t, 0, `"warnings":[]`, "", "sample", b.study, "-streamlines", jetLines)
	b.replaceSamples(t, "sets/*/87/track0.vtp", flowtest.LongTrackFile(6780))
	b.expect(t, 0, `"warnings":["streamlines \"jet\": 1 of 2 lines`, "warning: streamlines", "sample", b.study, "-streamlines", jetLines)
}

func TestSampleTakesForceGroups(t *testing.T) {
	b := newSolvedBench(t)
	b.expect(t, 0, `"outcome":"Complete"`, "", "sample", b.study, "-force", "bore:F0001", "-force", "all")
	var got sampleResult
	if err := json.Unmarshal(b.stdout.Bytes(), &got); err != nil || len(got.Forces) != 2 {
		t.Fatalf("got %s and err %v, want 2 forces", b.stdout.String(), err)
	}
	if got.Forces[0].Name != "bore" || math.Abs(got.Forces[0].Total.ForceN[0]-flowtest.PipeForceX) > 1e-12 ||
		math.Abs(got.Forces[0].Viscous.ForceN[0]-flowtest.PipeForceViscousX) > 1e-12 {
		t.Errorf("got bore force %+v, want axial force %g / viscous %g", got.Forces[0], flowtest.PipeForceX, flowtest.PipeForceViscousX)
	}
	if got.Forces[1].Name != "all" {
		t.Errorf("got second force %+v, want all", got.Forces[1])
	}
	b.expect(t, 2, "", "NAME[:PATCH,PATCH,...]", "sample", b.study, "-force", "bore:")
	b.expect(t, 2, "", "NAME[:PATCH,PATCH,...]", "sample", b.study, "-force", "bore:F0001:extra")
	b.expect(t, 2, `"error":`, "F0002", "sample", b.study, "-force", "outer:F0002")
}
