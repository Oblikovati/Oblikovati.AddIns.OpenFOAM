// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package main

import (
	"bytes"
	"context"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestProcessSignalStopsTheContext(t *testing.T) {
	var messages bytes.Buffer
	ctx, end := watchProcessSignals(context.Background(), &messages)
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("got no cancel after SIGTERM, want one")
	}
	end()
	if !strings.Contains(messages.String(), "terminated: the stop is in work") {
		t.Fatalf("got %q", messages.String())
	}
}
