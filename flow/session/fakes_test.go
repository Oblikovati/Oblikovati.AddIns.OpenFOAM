// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"bytes"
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

// quietComputer fails the test when the session looks at the computer.
type quietComputer struct{ t *testing.T }

func (c quietComputer) Env(name string) string {
	c.t.Errorf("the session read the variable %s", name)
	return ""
}

func (c quietComputer) Glob(pattern string) []string {
	c.t.Errorf("the session searched %s", pattern)
	return nil
}

func (c quietComputer) ReadFile(path string) ([]byte, error) {
	c.t.Errorf("the session read the file %s", path)
	return nil, errors.New("no file")
}

func (c quietComputer) Output(_ context.Context, argv ...string) ([]byte, error) {
	c.t.Errorf("the session started the command %q", argv)
	return nil, errors.New("no command")
}

func (c quietComputer) Run(_ context.Context, spec foamrun.ProcessSpec, _ string, _ foamrun.StopLadder) (foamrun.Exit, error) {
	c.t.Errorf("the session started the program %q", spec.Argv)
	return foamrun.Exit{Code: -1}, errors.New("no program")
}

func (c quietComputer) storeRoot() (string, error) {
	c.t.Error("the session asked for the case store")
	return "", errors.New("no store")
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

func newSession(t *testing.T, host client.Caller) (*session.Session, *logText) {
	computer, log := quietComputer{t}, &logText{}
	return session.New(session.Deps{
		Host: host, Probe: computer, Runner: computer, Window: foamrun.TestedWindow, StoreRoot: computer.storeRoot, Cores: func() int { return 4 },
		Log:   slog.New(slog.NewJSONHandler(log, nil)),
		Every: func(time.Duration) (<-chan time.Time, func()) { return nil, func() {} },
	}), log
}

// bench is a session that has started on a desk with one part.
type bench struct {
	*testing.T
	desk *hosttest.Desk
	flow *session.Session
	log  *logText
	host *client.Client // a different user of the same host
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
	flow, log := newSession(t, desk)
	desk.OnEvent(flow.Notify)
	flow.Start()
	flow.Settle()
	t.Cleanup(flow.Shutdown)
	return bench{t, desk, flow, log, client.New(desk)}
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
