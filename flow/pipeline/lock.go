// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"sync"
)

// lockSuffix is after the study ID, beside the case folder: the folder itself is
// replaced at the start of each run.
const lockSuffix = ".lock"

// lockOwner is the content of a lock file. Start is necessary, because the system
// gives the ID of a process that ended to a new one.
type lockOwner struct {
	Process int    `json:"process"`
	Start   string `json:"start"`
}

// errNoProcess is the answer of processStart for an ID without a running process.
var errNoProcess = errors.New("no such process")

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
// for a run of this process. A run of a different process that is alive is an error,
// and the lock of a process that ended is taken.
//
//	release, err := store.Lock(s.ID)
func (s Store) Lock(studyID string) (release func(), err error) {
	return s.lock(context.Background(), studyID)
}

func (s Store) lock(ctx context.Context, studyID string) (release func(), err error) {
	folder, err := s.CaseFolder(studyID)
	if err != nil {
		return nil, err
	}
	gate := processGates.gate(folder)
	select {
	case gate <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the run in the case folder %s: %w", folder, ctx.Err())
	}
	path := folder + lockSuffix
	if err := claimLock(path); err != nil {
		<-gate
		return nil, err
	}
	return sync.OnceFunc(func() {
		_ = os.Remove(path) // a lock file that stays names this process, and claimLock takes it
		<-gate
	}), nil
}

func claimLock(path string) error {
	start, err := processStart(os.Getpid())
	if err != nil {
		return fmt.Errorf("start time of this process: %w", err)
	}
	self := lockOwner{Process: os.Getpid(), Start: start}
	if err := writeLock(path, self); !errors.Is(err, fs.ErrExist) {
		return err
	}
	if err := clearLock(path, self); err != nil {
		return err
	}
	return writeLock(path, self)
}

// clearLock removes a lock whose owner ended.
func clearLock(path string, self lockOwner) error {
	seen, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) { // the owner released it in the meantime
		return nil
	}
	if err != nil {
		return fmt.Errorf("lock file: %w", err)
	}
	if err := refuseLiveOwner(path, seen, self); err != nil {
		return err
	}
	return removeDeadLock(path, seen)
}

// writeLock makes the file only when it is not there. The sync is for a loss of
// power, which can leave an empty file that names no process.
func writeLock(path string, owner lockOwner) error {
	raw, err := json.Marshal(owner)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("lock file: %w", err)
	}
	_, err = file.Write(raw)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return errors.Join(fmt.Errorf("lock file: %w", err), os.Remove(path))
	}
	return nil
}

// refuseLiveOwner gives an error when the owner runs or when that is not known. The
// caller has the gate of the folder, so a lock of this process itself is a rest.
func refuseLiveOwner(path string, raw []byte, self lockOwner) error {
	var owner lockOwner
	if err := json.Unmarshal(raw, &owner); err != nil || owner.Process <= 0 {
		return fmt.Errorf("lock file %s has %q, expected a process ID and a start time: remove the file if no other program runs this study", path, raw)
	}
	if owner == self {
		return nil
	}
	start, err := processStart(owner.Process)
	if errors.Is(err, errNoProcess) || (err == nil && start != owner.Start) {
		return nil
	}
	return errors.Join(fmt.Errorf("lock file %s: process %d runs this study, expected no other run: wait for its end or close that program", path, owner.Process), err)
}

// removeDeadLock removes the lock file that the caller has read. A different
// program can have replaced it since then, and a removal by name would remove its
// lock. The file is thus first moved, and then compared.
func removeDeadLock(path string, seen []byte) error {
	aside := path + "-" + strconv.Itoa(os.Getpid())
	err := os.Rename(path, aside)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("take the lock of a process that ended: %w", err)
	}
	moved, err := os.ReadFile(aside)
	if err == nil && bytes.Equal(moved, seen) {
		return os.Remove(aside)
	}
	return errors.Join(fmt.Errorf("lock file %s has now %q, expected %q: a different program took the study", path, moved, seen),
		err, os.Link(aside, path), os.Remove(aside))
}
