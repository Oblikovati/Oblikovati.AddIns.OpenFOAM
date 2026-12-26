// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

// lockSuffix is after the study ID, beside the case folder: the folder itself is
// replaced at the start of each run.
const lockSuffix = ".lock"

const (
	// lockAttempts is the number of times that a start tries to get the lock file,
	// when other programs take or release it at the same time.
	lockAttempts = 5
	lockPause    = 20 * time.Millisecond
)

// folderGates lets one run of this process at a time into a case folder. The lock
// file cannot do this, because it names only the process.
type folderGates struct {
	mutex sync.Mutex
	gates map[string]chan struct{} // a full channel is a closed gate
}

// processGates belongs to the process as the lock file does, thus two stores with
// the same root wait for each other.
var processGates = folderGates{gates: map[string]chan struct{}{}}

func (g *folderGates) gate(folder string) chan struct{} {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	// On Windows and macOS the IDs S1 and s1 are the same folder.
	key := strings.ToLower(folder)
	if g.gates[key] == nil {
		g.gates[key] = make(chan struct{}, 1)
	}
	return g.gates[key]
}

// Lock keeps all other runs out of the case of a study until the release. It waits
// for a run of this process. A run of a different process that is alive, or of a
// different computer, is an error. The lock of a process that ended is taken, after
// the end of the program that this process left behind.
//
//	release, err := store.Lock(s.ID)
func (s Store) Lock(studyID string) (release func(), err error) {
	lock, err := s.lock(context.Background(), studyID)
	if err != nil {
		return nil, err
	}
	return lock.release, nil
}

// caseLock is the lock of one run. Its release can be called more than one time. After
// keep, the release leaves the lock file, but it still lets the next run of this process
// in: that run ends the program of the file first, as after a crash.
type caseLock struct {
	path    string
	owner   lockOwner // with the last program that started
	kept    bool
	release func()
}

func (s Store) lock(ctx context.Context, studyID string) (*caseLock, error) {
	folder, err := s.CaseFolder(studyID)
	if err != nil {
		return nil, err
	}
	self, err := thisProcess()
	if err != nil {
		return nil, err
	}
	leaveGate, err := enterGate(ctx, folder)
	if err != nil {
		return nil, err
	}
	path := folder + lockSuffix
	if err := claimLock(ctx, path, self); err != nil {
		leaveGate()
		return nil, err
	}
	return newCaseLock(path, self, leaveGate), nil
}

func newCaseLock(path string, owner lockOwner, leaveGate func()) *caseLock {
	held := &caseLock{path: path, owner: owner}
	held.release = sync.OnceFunc(func() {
		if !held.kept {
			_ = os.Remove(path) // a lock file that stays names this process, and claimLock takes it
		}
		leaveGate()
	})
	return held
}

// enterGate waits for the other run of this process in the same case folder.
func enterGate(ctx context.Context, folder string) (leave func(), err error) {
	gate := processGates.gate(folder)
	select {
	case gate <- struct{}{}:
		return func() { <-gate }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the run in the case folder %s: %w", folder, ctx.Err())
	}
}

// recordProgram writes the program that has started into the lock file. After a crash
// of this process, the next start can thus end it.
func (l *caseLock) recordProgram(started foamrun.StartedProgram) error {
	l.owner.Program = &started
	return replaceLock(l.path, l.owner)
}

// keep is for a program that can still run: without the lock file, the next run would
// start a second solver in the same folder (ADR-0011). It writes the file again, because
// an error of the first writing is one reason to end a program.
func (l *caseLock) keep() error {
	l.kept = true
	return replaceLock(l.path, l.owner)
}

// claimLock makes the lock file. When a different program is quicker, the next
// attempt reads its lock, so that the error names the new owner.
func claimLock(ctx context.Context, path string, self lockOwner) error {
	refusal := fmt.Errorf("lock file %s: other programs changed it %d times, expected a lock that stays", path, lockAttempts)
	for range lockAttempts {
		err := createLock(path, self)
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		err = clearLock(ctx, path, self)
		if err != nil && !errors.Is(err, errLockContent) {
			return err
		}
		if err != nil { // the owner can be between the creation and the writing
			refusal = err
			time.Sleep(lockPause)
		}
	}
	return refusal
}

// clearLock removes a lock whose owner ended, after the program that it left behind.
func clearLock(ctx context.Context, path string, self lockOwner) error {
	seen, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) { // the owner released it in the meantime
		return nil
	}
	if err != nil {
		return fmt.Errorf("lock file: %w", err)
	}
	owner, err := parseOwner(path, seen)
	if err != nil {
		return err
	}
	if err := refuseLiveOwner(path, owner, self); err != nil {
		return err
	}
	if owner.Program != nil {
		if err := foamrun.EndLeftover(ctx, *owner.Program); err != nil {
			return fmt.Errorf("lock file %s: a program of an earlier run cannot be ended: %w", path, err)
		}
	}
	return removeDeadLock(path, seen)
}
