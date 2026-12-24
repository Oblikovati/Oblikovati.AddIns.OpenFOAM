// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"testing"
	"time"
)

func TestExtendGoesOnAfterTheCancel(t *testing.T) {
	parent, stop := context.WithCancel(context.Background())
	longer, release := extend(parent, 50*time.Millisecond)
	defer release()
	stop()
	if longer.Err() != nil {
		t.Fatal("the context ended with its parent, want more time")
	}
	select {
	case <-longer.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the context did not end after the grace")
	}
}

func TestExtendEndsWithItsRelease(t *testing.T) {
	parent, stop := context.WithCancel(context.Background())
	stop() // the grace has started, and the release must not wait for its end
	longer, release := extend(parent, time.Hour)
	release()
	if longer.Err() == nil {
		t.Fatal("the context goes on after its release")
	}
}
