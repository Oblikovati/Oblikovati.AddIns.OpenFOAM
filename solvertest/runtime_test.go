// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

// Package solvertest proves the engine with real OpenFOAM programs. Its tests need
// the build tag solvers and the label of an installation in FLOW_RUNTIME.
package solvertest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
)

// bench is what all tests of one start have in common.
type bench struct {
	ctx     context.Context // ends with an interrupt, so that no program stays
	runtime foamrun.Runtime
	window  foamrun.Window
	store   pipeline.Store
}

var testBench bench

func TestMain(m *testing.M) { os.Exit(runOnBench(m)) }

// runOnBench gives the exit code. A missing runtime is a failure and never a skip.
func runOnBench(m *testing.M) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	found := foamrun.Discover(ctx, foamrun.NewSystemProbe(), "")
	chosen, window, err := selectRuntime(found, os.Getenv("FLOW_RUNTIME"), os.Getenv("FLOW_WINDOW"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "solvertest: %v\n", err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "solvertest: runtime %q, %s\n", chosen.Label(), evidenceNote(chosen.Version()))
	code, err := runInFolder(m, bench{ctx: ctx, runtime: chosen, window: window})
	if err != nil {
		fmt.Fprintf(os.Stderr, "solvertest: folder of the cases: %v\n", err)
		return 1
	}
	return code
}

// runInFolder removes the folder of all cases after the tests.
func runInFolder(m *testing.M, b bench) (code int, err error) {
	folder, err := os.MkdirTemp("", "flow-solvertest-")
	if err != nil {
		return 1, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()
	if b.store, err = prepareFolder(folder); err != nil {
		return 1, err
	}
	testBench = b
	return m.Run(), nil
}

// prepareFolder also moves the temporary files into the folder. With a native runtime,
// mpirun leaves two files there when a rank crashes (Open MPI of the v2512 image).
func prepareFolder(folder string) (pipeline.Store, error) {
	temporary := filepath.Join(folder, "tmp")
	if err := errors.Join(os.Mkdir(temporary, 0o700), os.Setenv("TMPDIR", temporary)); err != nil {
		return pipeline.Store{}, err
	}
	return pipeline.OpenStore(filepath.Join(folder, "cases"))
}

// evidenceNote says if a run counts for the version window.
func evidenceNote(v foamrun.Version) string {
	if err := foamrun.TestedWindow.Accept(v); err != nil {
		return fmt.Sprintf("a development check and no evidence for the version window (%v)", err)
	}
	return "in the version window"
}

// selectRuntime finds the installation with the label. window is the text of
// FLOW_WINDOW: one API number that replaces the tested window, or "".
func selectRuntime(found []foamrun.Runtime, label, window string) (foamrun.Runtime, foamrun.Window, error) {
	accepted := foamrun.TestedWindow
	if window != "" {
		api, err := strconv.Atoi(window)
		if err != nil || api < 1 {
			return nil, nil, fmt.Errorf("FLOW_WINDOW is %q, expected one API number such as 2612", window)
		}
		accepted = foamrun.Window{api}
	}
	for _, candidate := range found {
		if label == "" || candidate.Label() != label {
			continue
		}
		if err := accepted.Accept(candidate.Version()); err != nil {
			return nil, nil, fmt.Errorf("runtime %q: %w; FLOW_WINDOW=<API number> permits a development check with a different version", label, err)
		}
		return candidate, accepted, nil
	}
	return nil, nil, fmt.Errorf("FLOW_RUNTIME is %q, expected the label of one of the %d installations of this computer:%s", label, len(found), labelLines(found))
}

func labelLines(found []foamrun.Runtime) string {
	var lines strings.Builder
	for _, r := range found {
		lines.WriteString("\n  " + r.Label())
	}
	return lines.String()
}

func TestSelectRuntime(t *testing.T) {
	old := foamrun.NewNative("/opt/a", foamrun.Version{API: 2512})
	tested := foamrun.NewNative("/opt/b", foamrun.Version{API: 2612})
	both := []foamrun.Runtime{old, tested}
	for _, c := range []struct{ name, label, window, fault string }{
		{"in the window", tested.Label(), "", ""},
		{"permitted version", old.Label(), "2512", ""},
		{"no label", "", "", "native 2512 /opt/a\n  native 2612 /opt/b"},
		{"unknown label", "native 1 /x", "", "2 installations"},
		{"outside the window", old.Label(), "", "expected one of 2606, 2612"},
		{"outside the given window", tested.Label(), "2512", "expected one of 2512"},
		{"window that is no number", old.Label(), "v2512", "expected one API number"},
	} {
		got, _, err := selectRuntime(both, c.label, c.window)
		if c.fault == "" && (err != nil || got.Label() != c.label) {
			t.Errorf("%s: got %v and the error %v, want the runtime", c.name, got, err)
		}
		if c.fault != "" && (err == nil || !strings.Contains(err.Error(), c.fault)) {
			t.Errorf("%s: got the error %v, want one with %q", c.name, err, c.fault)
		}
	}
}

// TestRuntimeInTheWindow compares the version from META-INFO/api-info, which the search
// reads, with the one that the programs print. It also meshes and solves the pipe.
func TestRuntimeInTheWindow(t *testing.T) {
	run := usualPipe(t, defaultCells)
	version := testBench.runtime.Version()
	if err := testBench.window.Accept(version); err != nil {
		t.Fatal(err)
	}
	if run.report.Version != version {
		t.Errorf("the report has the version %v, want %v", run.report.Version, version)
	}
	if build := "OPENFOAM=" + strconv.Itoa(version.API); !strings.Contains(readText(t, filepath.Join(run.folder, "log.blockMesh")), build) {
		t.Errorf("the log of blockMesh has no %q", build)
	}
	if !run.report.Mesh.OK || run.report.Mesh.Cells == 0 {
		t.Errorf("the mesh report is %+v, want a correct mesh with cells", run.report.Mesh)
	}
	if foreign := filesOfOtherUsers(t, run.folder); len(foreign) > 0 {
		t.Errorf("%d files belong to a different user, for example %s", len(foreign), foreign[0])
	}
}

func filesOfOtherUsers(t *testing.T, folder string) []string {
	t.Helper()
	var foreign []string
	err := filepath.Walk(folder, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if owner, known := info.Sys().(*syscall.Stat_t); !known || int(owner.Uid) != os.Getuid() {
			foreign = append(foreign, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return foreign
}

func readText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
