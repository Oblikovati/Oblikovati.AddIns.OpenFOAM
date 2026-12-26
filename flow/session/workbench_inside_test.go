// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"log/slog"
	"testing"

	"oblikovati.org/flow/flow/guard"
	"oblikovati.org/flow/flow/hosttest"
)

// A shutdown can come before the first call of the start. The host then has no surface, and a
// removal would log a warning about a fault that is not there.
func TestSurfaceThatWasNotSentIsNotRemoved(t *testing.T) {
	desk := hosttest.NewDesk()
	ended, end := context.WithCancel(context.Background())
	end()
	bench := &workbench{link: newLink(hostLine{host: desk, open: ended, patience: context.Background(), guard: guard.New(slog.New(slog.DiscardHandler), func() {})})}
	for _, show := range []func() error{bench.showPane, bench.addMenu, bench.showInspector} {
		if show() == nil {
			t.Error("got no error of a call after the end of the session")
		}
	}
	if err := bench.remove(); err != nil || len(desk.Calls()) != 0 {
		t.Errorf("got the calls %q and the error %v, want none", desk.Calls(), err)
	}
}
