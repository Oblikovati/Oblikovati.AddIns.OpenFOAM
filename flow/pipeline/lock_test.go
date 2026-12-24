// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// leaveLock writes the lock file of a different process for the study S1.
func leaveLock(t *testing.T, store Store, owner lockOwner) {
	t.Helper()
	raw, err := json.Marshal(owner)
	if err != nil {
		t.Fatal(err)
	}
	leaveLockText(t, store, string(raw))
}

func leaveLockText(t *testing.T, store Store, text string) (path string) {
	t.Helper()
	folder, err := store.CaseFolder("S1")
	if err != nil {
		t.Fatal(err)
	}
	path = folder + lockSuffix
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustStart(t *testing.T, process int) string {
	t.Helper()
	start, err := processStart(process)
	if err != nil {
		t.Fatal(err)
	}
	return start
}

func expectLocked(t *testing.T, store Store) {
	t.Helper()
	release, err := store.Lock("S1")
	if err != nil {
		t.Fatalf("got the error %v, want the lock", err)
	}
	release()
}

func TestLockIsAFileUntilTheRelease(t *testing.T) {
	store := testStore(t)
	release, err := store.Lock("S1")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(store.root + "/S1" + lockSuffix)
	if err != nil || !strings.Contains(string(raw), strconv.Itoa(os.Getpid())) {
		t.Fatalf("got the lock file %q and the error %v, want this process", raw, err)
	}
	release()
	release() // a second release must not end the lock of a later run
	if entries, _ := os.ReadDir(store.root); len(entries) != 0 {
		t.Fatalf("the store has %v after the release, want nothing", entries)
	}
}

func TestLockOfALiveProcessIsRefused(t *testing.T) {
	store, other := testStore(t), os.Getppid()
	leaveLock(t, store, lockOwner{Process: other, Start: mustStart(t, other)})
	for range 2 { // the first refusal must not block the second one
		if _, err := store.Lock("S1"); err == nil || !strings.Contains(err.Error(), strconv.Itoa(other)) {
			t.Fatalf("got the error %v, want one that names the process %d", err, other)
		}
	}
}

func TestLockOfADeadProcessIsTaken(t *testing.T) {
	ended := exec.Command(os.Args[0], "-test.run=^$")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := processStart(ended.Process.Pid); !errors.Is(err, errNoProcess) {
		t.Fatalf("got the error %v for a process that ended, want %v", err, errNoProcess)
	}
	store := testStore(t)
	leaveLock(t, store, lockOwner{Process: ended.Process.Pid, Start: "1"})
	expectLocked(t, store)
}

// The system uses process IDs again, so the ID alone is no proof.
func TestLockOfAnOlderProcessWithTheSameIDIsTaken(t *testing.T) {
	store := testStore(t)
	leaveLock(t, store, lockOwner{Process: os.Getppid(), Start: "an older process"})
	expectLocked(t, store)
}

func TestAnUnreadableLockIsRefused(t *testing.T) {
	store := testStore(t)
	for _, text := range []string{"", "{}", "process 12"} {
		path := leaveLockText(t, store, text)
		if _, err := store.Lock("S1"); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("got the error %v for the lock %q, want one that names %s", err, text, path)
		}
	}
}

// Two programs can find the same dead lock. The slower one must not remove the lock
// that the other one made in the meantime.
func TestRemoveDeadLockKeepsANewLock(t *testing.T) {
	path := leaveLockText(t, testStore(t), "new lock")
	if err := removeDeadLock(path, []byte("dead lock")); err == nil {
		t.Fatal("got no error for a lock that changed")
	}
	if text, err := os.ReadFile(path); err != nil || string(text) != "new lock" {
		t.Fatalf("got %q and the error %v, want the new lock", text, err)
	}
	if err := removeDeadLock(path, []byte("new lock")); err != nil {
		t.Fatal(err)
	}
	if err := removeDeadLock(path, []byte("new lock")); err != nil {
		t.Fatalf("got the error %v for a lock that is gone", err)
	}
}

func TestLockWaitsForTheSameStudyOnly(t *testing.T) {
	store := testStore(t)
	release, err := store.Lock("S1")
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.Lock("S2")
	if err != nil {
		t.Fatal(err)
	}
	other()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := store.lock(ctx, "S1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got the error %v, want the end of the wait", err)
	}
	time.AfterFunc(20*time.Millisecond, release)
	expectLocked(t, store)
}

func TestLockRefusesAWrongStudyID(t *testing.T) {
	if _, err := testStore(t).Lock("../S1"); err == nil {
		t.Fatal("got no error")
	}
}

func TestProcessStartIsStableAndDifferent(t *testing.T) {
	first := mustStart(t, os.Getpid())
	time.Sleep(20 * time.Millisecond) // more than one clock tick
	if second := mustStart(t, os.Getpid()); first == "" || second != first {
		t.Fatalf("got the start times %q and %q for this process, want equal ones", first, second)
	}
}
