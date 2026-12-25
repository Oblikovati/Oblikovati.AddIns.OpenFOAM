// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/study"
)

// expect runs a command line and checks the exit code and parts of the outputs.
func (b *bench) expect(t *testing.T, code int, inStdout, inStderr string, args ...string) {
	t.Helper()
	if got := b.call(args...); got != code {
		t.Fatalf("%q: got the exit code %d, want %d; stdout %s stderr %s", args, got, code, b.stdout.String(), b.stderr.String())
	}
	if !strings.Contains(b.stdout.String(), inStdout) || !strings.Contains(b.stderr.String(), inStderr) {
		t.Fatalf("%q: got stdout %q and stderr %q, want %q and %q", args, b.stdout.String(), b.stderr.String(), inStdout, inStderr)
	}
}

func TestCheckPrintsFindingsAsJSON(t *testing.T) {
	b := newBench(t)
	s := flowtest.PipeStudy(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
	s.ID, s.Conditions = "open", s.Conditions[:1]
	b.expect(t, 2, `"code":"pressure.noReference"`, "", "check", b.writeStudy(t, s))
	if _, found := b.answer(t)["findings"]; !found {
		t.Fatalf("got %s", b.stdout.String())
	}
	b.expect(t, 0, `{"findings":[]}`, "", "check", b.study)
}

func TestUsageErrorsPrintNothingOnStandardOutput(t *testing.T) {
	b := newBench(t)
	cases := map[string][]string{
		"expected a command":     {},
		"export, run, or sample": {"launch"},
		"expected 1 file":        {"check"},
		"got 2":                  {"check", b.study, b.study},
		"expected 3":             {"export", b.study},
		"-ranks":                 {"check", b.study, "-ranks", "2"},
		"-store":                 {"export", "-store", "x", b.study, b.snapshot, "out"},
		"ranks is 0":             {"run", b.study, b.snapshot, "-ranks", "0"},
		"ranks is two":           {"run", b.study, b.snapshot, "-ranks", "two"},
		"given two times":        {"run", "-ranks", "1", b.study, b.snapshot, "-ranks", "2"},
		"expected a value":       {"run", b.study, b.snapshot, "-runtime", ""},
		"needs an argument":      {"run", b.study, b.snapshot, "-store"},
		"expected 0 files":       {"runtimes", "x"},
		"not defined: -force":    {"run", b.study, "--force", b.snapshot},
	}
	for message, args := range cases {
		b.expect(t, 2, "", message, args...)
		if b.stdout.Len() != 0 || !strings.Contains(b.stderr.String(), "usage:") {
			t.Errorf("%q: got stdout %q and stderr %q", args, b.stdout.String(), b.stderr.String())
		}
	}
	b.expect(t, 0, "", "usage:", "help")
	b.expect(t, 0, "", "usage:", "run", "-h")
	if len(b.runner.Commands()) != 0 {
		t.Fatalf("got the programs %q", b.runner.Commands())
	}
}

func TestUnreadableFilesGiveExitCode2(t *testing.T) {
	b := newBench(t)
	broken := b.write(t, "broken.json", []byte("{"))
	for _, args := range [][]string{
		{"check", "/no/such/study.json"}, {"check", broken},
		{"export", b.study, broken, filepath.Join(b.directory, "out")},
		{"run", b.study, "/no/such/snapshot.json"}, {"run", broken, b.snapshot},
	} {
		b.expect(t, 2, `"error":`, "flowcase: ", args...)
		b.answer(t)
	}
}

func TestRuntimesListsEachInstallation(t *testing.T) {
	b := newBench(t)
	b.tool.probe = fakeComputer{map[string]string{root2512: "2512"}}
	b.expect(t, 0, `{"runtimes":[{"label":"native 2512 /usr/lib/openfoam/openfoam2512","version":2512,"tested":false}]}`, "", "runtimes")
	b.tool.probe = fakeComputer{}
	b.expect(t, 0, `{"runtimes":[]}`, "no OpenFOAM", "runtimes")
}

func TestExportNeedsNoRuntime(t *testing.T) {
	b := newBench(t)
	b.tool.probe, b.tool.runner, b.tool.storeRoot = nil, nil, nil
	folder := filepath.Join(b.directory, "out")
	b.expect(t, 0, `"folder":`, "", "export", b.study, b.snapshot, folder, "-ranks", "2")
	script, err := os.ReadFile(filepath.Join(folder, "Allrun"))
	if err != nil || !strings.Contains(string(script), "mpirun -np 2 simpleFoam -parallel") {
		t.Fatalf("got %v and %s", err, script)
	}
}

// An export is for other persons and computers. The report of a run and the label of
// the runtime, which has a path of this computer, stay in the case store.
func TestExportHasNothingOfARun(t *testing.T) {
	b := newBench(t)
	b.expect(t, 0, "native 2612", "", "run", b.study, b.snapshot)
	if _, err := os.Stat(filepath.Join(b.store, "S1", "flowReport.json")); err != nil {
		t.Fatalf("got %v, want the report of the run in the store", err)
	}
	folder := filepath.Join(b.directory, "out")
	b.expect(t, 0, `"folder":`, "", "export", b.study, b.snapshot, folder)
	files := 0
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		files++
		raw, err := os.ReadFile(path)
		if entry.Name() == "flowReport.json" || strings.Contains(string(raw), "native 2612") || strings.Contains(string(raw), root2612) {
			t.Errorf("the export has %s with a report or the label of the runtime", path)
		}
		return err
	})
	if err != nil || files < 15 {
		t.Fatalf("got %d files and the error %v, want a complete case", files, err)
	}
}

func TestExportRefusesAFolderWithFiles(t *testing.T) {
	b := newBench(t)
	b.expect(t, 2, `"error":`, "an empty folder", "export", b.study, b.snapshot, b.directory)
	entries, err := os.ReadDir(b.directory)
	if err != nil || len(entries) != 2 {
		t.Fatalf("got %d entries, %v: want only the two files of the bench", len(entries), err)
	}
}

func TestStudyThatIsNotLaminar(t *testing.T) {
	b := newBench(t)
	s := flowtest.PipeStudy(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
	s.ID, s.Conditions[0].Value.Value = "fast", 100
	fast, folder := b.writeStudy(t, s), filepath.Join(b.directory, "out")
	b.expect(t, 2, "regime.turbulent", "", "export", fast, b.snapshot, folder)
	b.expect(t, 2, "regime.turbulent", "", "run", fast, b.snapshot)
	if _, err := os.Stat(folder); err == nil || len(b.runner.Commands()) != 0 {
		t.Fatalf("got a folder or the programs %q", b.runner.Commands())
	}
}

// The face had two holes when the user selected the second one, and now it has one.
func TestAChangedLoopIsRefusedBeforeTheCase(t *testing.T) {
	b := newBench(t)
	s := flowtest.PipeStudy(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
	s.ID, s.Openings[0].Loop = "changed", 2
	s.SetWitness("L0001", study.LoopWitness{AreaM2: 1e-5})
	changed, folder := b.writeStudy(t, s), filepath.Join(b.directory, "out")
	const finding = "opening.loopChanged (L0001)"
	b.expect(t, 2, finding, finding, "export", changed, b.snapshot, folder)
	b.expect(t, 2, finding, finding, "run", changed, b.snapshot)
	if _, err := os.Stat(folder); err == nil || len(b.runner.Commands()) != 0 {
		t.Fatalf("got a folder or the programs %q", b.runner.Commands())
	}
}

func TestRunMapsTheOutcomeToTheExitCode(t *testing.T) {
	cases := []struct {
		outcome string
		code    int
		fault   func(*bench)
	}{
		{"Complete", 0, func(*bench) {}},
		{"NotConverged", 3, func(b *bench) { b.solverScript(flowtest.SolverLog(false), nil) }},
		{"Diverged", 4, func(b *bench) {
			b.solverScript(flowtest.SolverLog(true), flowtest.OpeningFiles("L0001", 1e30, -1.57e-7))
		}},
		{"Stopped", 5, (*bench).interruptSolve},
		{"Failed", 6, func(b *bench) {
			script := b.runner.Scripts["checkMesh"]
			script.Log = "Failed 1 mesh checks.\n\nEnd\n\n"
			b.runner.Scripts["checkMesh"] = script
		}},
	}
	for _, c := range cases {
		t.Run(c.outcome, func(t *testing.T) {
			b := newBench(t)
			c.fault(b)
			b.expect(t, c.code, `"outcome":"`+c.outcome+`"`, "Mesh", "run", b.study, b.snapshot)
			b.answer(t)
		})
	}
}

// solverScript changes the log of the solver, and the files that it names.
func (b *bench) solverScript(log string, files map[string]string) {
	script := b.runner.Scripts["simpleFoam"]
	script.Log = log
	for name, content := range files {
		script.Files[name] = content
	}
	b.runner.Scripts["simpleFoam"] = script
}

func TestInterruptSaysThatTheStopIsInWork(t *testing.T) {
	b := newBench(t)
	b.interruptSolve()
	b.expect(t, 5, `"outcome":"Stopped"`, "ends nothing by force", "run", b.study, b.snapshot)
}

func TestRunSelectsTheStoreAndTheRanks(t *testing.T) {
	b := newBench(t)
	b.runner = flowtest.PipeRunner(3)
	b.tool.runner = b.runner
	other := filepath.Join(b.directory, "other")
	b.expect(t, 0, `"runtimeLabel":"native 2612 `, filepath.Join(other, "S1"), "run", "-store", other, b.study, "-ranks=3", b.snapshot)
	if !slices.Contains(b.runner.Commands(), "mpirun -np 3 simpleFoam -parallel") {
		t.Fatalf("got %q", b.runner.Commands())
	}
	if _, err := os.Stat(filepath.Join(other, "S1", "system", "controlDict")); err != nil {
		t.Fatal(err)
	}
}

func TestRunRefusesARuntime(t *testing.T) {
	b := newBench(t)
	b.tool.probe = fakeComputer{map[string]string{root2512: "2512"}}
	b.expect(t, 2, "2606, 2612", "2512", "run", b.study, b.snapshot)
	b.expect(t, 2, "native 2512 "+root2512, "2606, 2612", "run", b.study, b.snapshot, "-runtime", "native 2512 "+root2512)
	b.expect(t, 2, "native 2512 "+root2512, "nothing", "run", b.study, b.snapshot, "-runtime", "nothing")
	b.tool.probe = fakeComputer{}
	b.expect(t, 2, `"error":`, "no OpenFOAM", "run", b.study, b.snapshot)
	if len(b.runner.Commands()) != 0 {
		t.Fatalf("got the programs %q", b.runner.Commands())
	}
}

func TestRunTakesTheFirstTestedRuntime(t *testing.T) {
	b := newBench(t)
	b.tool.probe = fakeComputer{map[string]string{root2612: "2612", "/usr/lib/openfoam/openfoam2706": "2706"}}
	b.expect(t, 0, `"runtimeLabel":"native 2612 `, "", "run", b.study, b.snapshot)
}

func TestRunRefusesAStoreThatCannotBeUsed(t *testing.T) {
	b := newBench(t)
	b.expect(t, 2, `"error":`, "with space", "run", b.study, b.snapshot, "-store", filepath.Join(b.directory, "with space"))
}

func TestExportIntoAFolderWithoutParentIsAUsageError(t *testing.T) {
	b := newBench(t)
	folder := filepath.Join(b.directory, "absent", "case")
	b.expect(t, 2, `"error":`, "an empty folder", "export", b.study, b.snapshot, folder)
}

// Only a run has a program to stop. Ctrl-C ends each other command at once.
func TestOnlyRunHasTheStopHandler(t *testing.T) {
	b := newBench(t)
	b.expect(t, 0, "", "", "check", b.study)
	b.expect(t, 0, "", "", "runtimes")
	b.expect(t, 0, "", "", "export", b.study, b.snapshot, filepath.Join(b.directory, "out"))
	if b.watches != 0 {
		t.Fatalf("got %d stop handlers for commands without a run", b.watches)
	}
	b.expect(t, 0, "", "", "run", b.study, b.snapshot)
	if b.watches != 1 {
		t.Fatalf("got %d stop handlers for one run", b.watches)
	}
}

// closedPipe is a standard error that nobody reads any more.
type closedPipe struct{}

func (closedPipe) Write([]byte) (int, error) { return 0, syscall.EPIPE }

func TestRunGoesOnWhenProgressCannotBeWritten(t *testing.T) {
	b := newBench(t)
	b.tool.stderr = &lockedWriter{to: closedPipe{}}
	b.expect(t, 0, `"outcome":"Complete"`, "", "run", b.study, b.snapshot)
}

func TestRefusedDefaultStoreNamesTheFlag(t *testing.T) {
	b := newBench(t)
	b.store = filepath.Join(b.directory, "home of ana", "cases")
	b.expect(t, 2, `"error":`, "-store", "run", b.study, b.snapshot)
}

func TestUserStoreRoot(t *testing.T) {
	env := map[string]string{"HOME": "/home/ana", "LOCALAPPDATA": "/local"}
	get := func(name string) string { return env[name] }
	for goos, want := range map[string]string{
		"linux":   "/home/ana/.local/share/oblikovati-flow/cases",
		"darwin":  "/home/ana/.oblikovati/flow/cases",
		"windows": "/local/oblikovati-flow/cases",
	} {
		got, err := userStoreRoot(goos, get)
		if err != nil || got != filepath.FromSlash(want) {
			t.Errorf("%s: got %q, %v", goos, got, err)
		}
		if goos != "windows" { // a test on Unix cannot judge a drive path
			if err := foamrun.CheckCasePath(got); err != nil {
				t.Errorf("%s: the default store is refused: %v", goos, err)
			}
		}
	}
	env["XDG_DATA_HOME"] = "/data"
	if got, err := userStoreRoot("linux", get); err != nil || got != filepath.FromSlash("/data/oblikovati-flow/cases") {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := userStoreRoot("linux", func(string) string { return "" }); err == nil || !strings.Contains(err.Error(), "-store") {
		t.Errorf("got %v, want an error that names -store", err)
	}
}
