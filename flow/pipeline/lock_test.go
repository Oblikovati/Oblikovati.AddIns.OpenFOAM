// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/foamrun"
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
	start, err := foamrun.ProcessStart(process)
	if err != nil {
		t.Fatal(err)
	}
	return start
}

func thisHost(t *testing.T) string {
	t.Helper()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	return host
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
	leaveLock(t, store, lockOwner{Host: thisHost(t), Process: other, Start: mustStart(t, other)})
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
	store := testStore(t)
	leaveLock(t, store, lockOwner{Host: thisHost(t), Process: ended.Process.Pid, Start: "1"})
	expectLocked(t, store)
}

// The system uses process IDs again, so the ID alone is no proof.
func TestLockOfAnOlderProcessWithTheSameIDIsTaken(t *testing.T) {
	store := testStore(t)
	leaveLock(t, store, lockOwner{Host: thisHost(t), Process: os.Getppid(), Start: "an older process"})
	expectLocked(t, store)
}

func TestAnUnreadableLockIsRefused(t *testing.T) {
	store := testStore(t)
	for _, text := range []string{"", "{}", "process 12", `{"process":12,"start":"1"}`} {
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
	if err := removeDeadLock(path, []byte("dead lock")); err != nil {
		t.Fatal(err)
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

// The process ID of a different computer says nothing about the processes here.
// Windows does not replace a file that a different program has open, for example a second
// Flow that reads the owner of the lock.
func TestALockThatIsReadIsReplaced(t *testing.T) {
	path := leaveLockText(t, testStore(t), "old")
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(2*lockPause, func() { _ = reader.Close() })
	if err := replaceLock(path, lockOwner{Host: "here", Process: 7}); err != nil {
		t.Fatalf("got the error %v while a program reads the lock, want a new lock", err)
	}
	raw, err := os.ReadFile(path)
	if owner, fault := parseOwner(path, raw); err != nil || fault != nil || owner.Process != 7 {
		t.Errorf("got the lock %q (%v, %v), want the process 7", raw, err, fault)
	}
}

func TestLockOfADifferentComputerIsRefused(t *testing.T) {
	store := testStore(t)
	leaveLock(t, store, lockOwner{Host: "workstation-7", Process: os.Getppid(), Start: "an older process"})
	if _, err := store.Lock("S1"); err == nil || !strings.Contains(err.Error(), "workstation-7") {
		t.Fatalf("got the error %v, want one that names the computer", err)
	}
}

// The quicker program has already replaced the dead lock that this one has read.
func TestTheSlowerProgramNamesTheNewOwner(t *testing.T) {
	store, other := testStore(t), os.Getppid()
	leaveLock(t, store, lockOwner{Host: thisHost(t), Process: other, Start: mustStart(t, other)})
	if err := removeDeadLock(store.root+"/S1"+lockSuffix, []byte("dead lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Lock("S1"); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("process %d runs this study", other)) {
		t.Fatalf("got the error %v, want one that names the process %d", err, other)
	}
}

func TestPutBackKeepsANewerLock(t *testing.T) {
	path := leaveLockText(t, testStore(t), "newer lock")
	if err := os.WriteFile(path+"-1", []byte("new lock"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := putBack(path+"-1", path); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(path); err != nil || string(text) != "newer lock" {
		t.Fatalf("got %q and the error %v, want the newer lock", text, err)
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
