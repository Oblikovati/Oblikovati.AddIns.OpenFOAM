// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

// lockOwner is the content of a lock file. Start is necessary, because the system
// gives the ID of a process that ended to a new one, and Host, because a store can be
// on a disk that computers share. Program is the last program that the owner started.
type lockOwner struct {
	Host    string                  `json:"host"`
	Process int                     `json:"process"`
	Start   string                  `json:"start"`
	Program *foamrun.StartedProgram `json:"program,omitempty"`
}

// errLockContent is for a lock file that names no process.
var errLockContent = errors.New("the lock file has no owner")

func thisProcess() (lockOwner, error) {
	host, err := os.Hostname()
	if err != nil {
		return lockOwner{}, fmt.Errorf("name of this computer: %w", err)
	}
	start, err := foamrun.ProcessStart(os.Getpid())
	if err != nil {
		return lockOwner{}, fmt.Errorf("start time of this process: %w", err)
	}
	return lockOwner{Host: host, Process: os.Getpid(), Start: start}, nil
}

func parseOwner(path string, raw []byte) (lockOwner, error) {
	var owner lockOwner
	if err := json.Unmarshal(raw, &owner); err != nil || owner.Process <= 0 || owner.Host == "" {
		return lockOwner{}, fmt.Errorf("%w: %s has %q, expected a computer, a process ID, and a start time: remove the file if no other program runs this study", errLockContent, path, raw)
	}
	return owner, nil
}

// refuseLiveOwner gives an error when the owner runs or when that is not known. The
// caller has the gate of the folder, so a lock of this process itself is a rest.
func refuseLiveOwner(path string, owner, self lockOwner) error {
	if owner.Host != self.Host {
		return fmt.Errorf("lock file %s: process %d on the computer %q runs this study, expected no run on a computer other than %q: remove the file if that program has ended",
			path, owner.Process, owner.Host, self.Host)
	}
	if owner.Process == self.Process && owner.Start == self.Start {
		return nil
	}
	start, err := foamrun.ProcessStart(owner.Process)
	if errors.Is(err, foamrun.ErrNoProcess) || (err == nil && start != owner.Start) {
		return nil
	}
	return errors.Join(fmt.Errorf("lock file %s: process %d runs this study, expected no other run: wait for its end or close that program", path, owner.Process), err)
}

// createLock makes the file only when it is not there.
func createLock(path string, owner lockOwner) error {
	return writeOwner(path, owner, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
}

// replaceLock changes the file in one step, so that a reader never finds a part.
func replaceLock(path string, owner lockOwner) error {
	made := asideName(path)
	if err := writeOwner(made, owner, os.O_CREATE|os.O_TRUNC|os.O_WRONLY); err != nil {
		return err
	}
	if err := renameSoon(made, path); err != nil {
		return errors.Join(fmt.Errorf("lock file: %w", err), os.Remove(made))
	}
	return nil
}

// renameSoon tries again, because Windows refuses to replace a file while a different
// program reads it.
func renameSoon(from, to string) error {
	err := os.Rename(from, to)
	for range lockAttempts {
		if err == nil {
			return nil
		}
		time.Sleep(lockPause)
		err = os.Rename(from, to)
	}
	return err
}

// asideName is a name that only this process uses.
func asideName(path string) string { return path + "-" + strconv.Itoa(os.Getpid()) }

// writeOwner has a sync for a loss of power, which can leave an empty file that names
// no process.
func writeOwner(path string, owner lockOwner, flags int) error {
	raw, err := json.Marshal(owner)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return fmt.Errorf("lock file: %w", err)
	}
	_, err = file.Write(raw)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return errors.Join(fmt.Errorf("lock file: %w", err), os.Remove(path))
	}
	return nil
}

// removeDeadLock removes the lock file that the caller has read. A different
// program can have replaced it since then, and a removal by name would remove its
// lock. The file is thus first moved, and then compared. A new lock goes back to its
// place, where the next attempt reads it.
func removeDeadLock(path string, seen []byte) error {
	aside := asideName(path)
	err := os.Rename(path, aside)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("take the lock of a process that ended: %w", err)
	}
	moved, err := os.ReadFile(aside)
	if err != nil || !bytes.Equal(moved, seen) {
		err = errors.Join(err, putBack(aside, path))
	}
	return errors.Join(err, os.Remove(aside))
}

// putBack does not replace a lock file that its owner has written in the meantime.
func putBack(aside, path string) error {
	if err := os.Link(aside, path); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("give the lock back to its owner: %w", err)
	}
	return nil
}
