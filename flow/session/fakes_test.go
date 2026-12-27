// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/session"
)

// computer has only the files of the map, and starts no program. It keeps what the session
// asked for, because Flow must not look at the computer before the workbench opens.
type computer struct {
	mu       sync.Mutex
	files    map[string]string
	root     string // the case store
	cores    int    // 0 is the usual number of 4
	availMem int64  // 0 is the usual 64 GiB
	asked    []string
	// runner has the scripts of the programs. Without it, no program can start.
	runner *flowtest.ScriptedRunner
}

func (c *computer) note(what string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, what)
}

func (c *computer) questions() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.asked)
}

// install puts an OpenFOAM version into its package folder.
func (c *computer) install(api string) {
	folder := "/usr/lib/openfoam/openfoam" + api
	c.files[folder+"/META-INFO/api-info"] = "api=" + api + "\npatch=0\n"
	c.files[folder+"/etc/openfoam"] = "#!/bin/bash\n"
}

func (c *computer) Env(name string) string {
	c.note("variable " + name)
	return ""
}

func (c *computer) Glob(pattern string) []string {
	c.note("search " + pattern)
	var folders []string
	for file := range c.files {
		if folder, isLauncher := strings.CutSuffix(file, "/etc/openfoam"); isLauncher {
			folders = append(folders, folder)
		}
	}
	return folders
}

func (c *computer) ReadFile(path string) ([]byte, error) {
	c.note("file " + path)
	text, found := c.files[path]
	if !found {
		return nil, errors.New("no file")
	}
	return []byte(text), nil
}

func (c *computer) Output(_ context.Context, argv ...string) ([]byte, error) {
	c.note("command " + strings.Join(argv, " "))
	return nil, errors.New("no command")
}

func (c *computer) Run(ctx context.Context, spec foamrun.ProcessSpec, logPath string, ladder foamrun.StopLadder) (foamrun.Exit, error) {
	c.note("program " + strings.Join(spec.Argv, " "))
	if c.runner != nil {
		return c.runner.Run(ctx, spec, logPath, ladder)
	}
	return foamrun.Exit{Code: -1}, errors.New("no program")
}

func (c *computer) physicalCores() int { return cmp.Or(c.cores, 4) }

func (c *computer) availableMemory() (int64, bool) {
	if c.availMem < 0 {
		return 0, false
	}
	return cmp.Or(c.availMem, int64(64<<30)), true
}

func (c *computer) storeRoot() (string, error) {
	c.note("case store")
	if c.root == "" {
		return "", errors.New("no store")
	}
	return c.root, nil
}

// gatedHost keeps each call whose method begins with the prefix until the gate is open.
type gatedHost struct {
	client.Caller
	prefix string
	gate   chan struct{}
}

func (h gatedHost) Call(method string, req []byte) ([]byte, error) {
	if strings.HasPrefix(method, h.prefix) {
		<-h.gate
	}
	return h.Caller.Call(method, req)
}

// cancellingHost is a host that is too busy: it cancels each call before it runs.
type cancellingHost struct{}

func (cancellingHost) Call(string, []byte) ([]byte, error) {
	return nil, errors.New("request was cancelled before execution")
}

// logText is the log of a session, which more than one goroutine writes.
type logText struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *logText) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *logText) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

func newSession(host client.Caller, c *computer) (*session.Session, *logText) {
	log := &logText{}
	return session.New(session.Deps{
		Host: host, Probe: c, Runner: c, Window: foamrun.TestedWindow, StoreRoot: c.storeRoot, Cores: c.physicalCores,
		AvailableMemory: c.availableMemory,
		Log:             slog.New(slog.NewJSONHandler(log, nil)),
		Every: func(period time.Duration) (<-chan time.Time, func()) {
			ticker := time.NewTicker(period)
			return ticker.C, ticker.Stop
		},
	}), log
}

// bench is a session that has started on a desk with one part.
type bench struct {
	*testing.T
	desk     *hosttest.Desk
	flow     *session.Session
	log      *logText
	host     *client.Client // a different user of the same host
	computer *computer
}

func newBench(t *testing.T) bench {
	t.Helper()
	return startOn(t, deskWithAPart())
}

func deskWithAPart() *hosttest.Desk {
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	return desk
}

func startOn(t *testing.T, desk *hosttest.Desk) bench {
	t.Helper()
	return startWith(t, desk, &computer{files: map[string]string{}, root: t.TempDir()})
}

func startWith(t *testing.T, desk *hosttest.Desk, c *computer) bench {
	t.Helper()
	return startBetween(t, desk, desk, c)
}

// startThrough starts a session whose calls go through a different caller to the desk.
func startThrough(t *testing.T, desk *hosttest.Desk, host client.Caller) bench {
	t.Helper()
	return startBetween(t, desk, host, &computer{files: map[string]string{}, root: t.TempDir()})
}

func startBetween(t *testing.T, desk *hosttest.Desk, host client.Caller, c *computer) bench {
	t.Helper()
	flow, log := newSession(host, c)
	desk.OnEvent(flow.Notify)
	flow.Start()
	flow.Settle()
	t.Cleanup(flow.Shutdown)
	return bench{t, desk, flow, log, client.New(desk), c}
}

// command starts a command as a button of the window does.
func (b bench) command(id string) {
	b.Helper()
	if _, err := b.host.Commands().Execute(id); err != nil {
		b.Fatal(err)
	}
	b.flow.Settle()
}

// drawResult puts a result with its legend into the view, as a run will do.
func (b bench) drawResult() {
	b.Helper()
	point := wire.GraphicsPrimitive{Kind: "points", Coordinates: []float64{0, 0, 0}}
	_, err := b.host.Graphics().Set(wire.SetClientGraphicsArgs{ClientId: "flow.result", Nodes: []wire.GraphicsNode{{Primitives: []wire.GraphicsPrimitive{point}}}})
	_, legendErr := b.host.Graphics().SetLegend(wire.ViewportLegendSpec{ID: "flow.legend", Title: "Pressure", MapperName: types.ColormapViridis, Max: 1})
	if err := errors.Join(err, legendErr); err != nil {
		b.Fatal(err)
	}
}

func (b bench) expectOpen(want bool) {
	b.Helper()
	environment, active := b.desk.Environment()
	if active != want || want && environment.ID != "com.oblikovati.flow.workbench" {
		b.Errorf("got the environment %q (active: %v), want the workbench active: %v", environment.ID, active, want)
	}
}

func (b bench) expectSurfaces(want bool) {
	b.Helper()
	_, pane := b.desk.Pane("flow.tree")
	_, window := b.desk.Window("flow.inspector")
	if pane != want || window != want {
		b.Errorf("got the pane: %v, and the inspector: %v, want both: %v", pane, window, want)
	}
}

func (b bench) expectResult(want bool) {
	b.Helper()
	if _, drawn := b.desk.Graphics("flow.result"); drawn != want || (len(b.desk.Legends()) != 0) != want {
		b.Errorf("got a result: %v, and %d legends, want both: %v", drawn, len(b.desk.Legends()), want)
	}
}

func (b bench) expectQuietLog() {
	b.Helper()
	if text := b.log.String(); text != "" {
		b.Errorf("got the log %s, want an empty one", text)
	}
}

func count(calls []string, method string) int {
	return len(slices.DeleteFunc(slices.Clone(calls), func(c string) bool { return c != method }))
}
