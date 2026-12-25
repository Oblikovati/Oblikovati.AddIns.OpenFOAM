// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
)

// lockedWriter lets the progress of a run and the signal messages share a stream.
type lockedWriter struct {
	mutex sync.Mutex
	to    io.Writer
}

// Write writes one message at a time.
//
//	fmt.Fprintln(&lockedWriter{to: os.Stderr}, "Mesh")
func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	return w.to.Write(p)
}

// stopOnSignal cancels the context at the first signal. A further signal only
// gives the message again: a forced end would leave a solver that runs. end
// stops the watch and returns after the last message.
func stopOnSignal(parent context.Context, signals <-chan os.Signal, stderr io.Writer) (ctx context.Context, end func()) {
	ctx, cancel := context.WithCancel(parent)
	done, watched := make(chan struct{}), make(chan struct{})
	stop := func(received os.Signal) {
		fmt.Fprintf(stderr, "flowcase: %v: the stop is in work (stop file, then end signal, then kill). "+
			"A further signal ends nothing by force; wait for the result.\n", received)
		cancel()
	}
	go func() {
		defer close(watched)
		for {
			select {
			case received := <-signals:
				stop(received)
			case <-done:
				return
			}
		}
	}()
	return ctx, func() { close(done); <-watched; cancel() }
}
