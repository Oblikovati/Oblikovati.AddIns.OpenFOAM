// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// childModes are the programs that the test binary can be. FLOW_CHILD names one,
// and the arguments are its folder and, for the engine, the subcommand.
var childModes = map[string]func(folder string){
	"obey":   obeyChild,
	"ignore": ignoreChild,
	"spawn":  spawnChild,
	"leave":  leaveChild,
	"talk":   talkChild,
	"fail":   func(string) { fmt.Fprint(os.Stderr, "no such thing"); os.Exit(3) },
	"engine": engineChild,
	"lost":   func(string) { namedEngineChild(true) },
	"in use": func(string) { namedEngineChild(false) },
	"host":   hostChild,
}

// childLife ends a child that a faulty test left behind.
const childLife = 30 * time.Second

func TestMain(m *testing.M) {
	mode := os.Getenv("FLOW_CHILD")
	if mode == "" {
		os.Exit(m.Run())
	}
	childModes[mode](os.Args[1])
}

// childCommand makes the test binary a child of the given mode for this test.
func childCommand(t *testing.T, mode, folder string) []string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FLOW_CHILD", mode)
	return []string{executable, folder}
}

func mark(folder, name, text string) {
	partial := filepath.Join(folder, name+".partial")
	if err := os.WriteFile(partial, []byte(text), 0o600); err != nil {
		panic(err)
	}
	if err := os.Rename(partial, filepath.Join(folder, name)); err != nil {
		panic(err)
	}
}

func marked(folder, name string) bool {
	_, err := os.Stat(filepath.Join(folder, name))
	return err == nil
}

// awaitMark waits for the file, but not longer than the life of a child.
func awaitMark(folder, name string) {
	for end := time.Now().Add(childLife); !marked(folder, name) && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
}

// obeyChild ends when the stop file is there, and also at the end signal.
func obeyChild(folder string) {
	mark(folder, "ready", "")
	awaitMark(folder, "stop")
}

func ignoreChild(folder string) {
	signal.Ignore(syscall.SIGTERM, os.Interrupt)
	mark(folder, "ready", strconv.Itoa(os.Getpid()))
	time.Sleep(childLife)
}

// startGrandchild starts a program that ignores the end signal and has the same
// log file. It gives the folder of the grandchild.
func startGrandchild(folder string, change func(*exec.Cmd)) {
	below := filepath.Join(folder, "grandchild")
	if err := os.MkdirAll(below, 0o700); err != nil {
		panic(err)
	}
	command := exec.Command(os.Args[0], below)
	command.Env = append(os.Environ(), "FLOW_CHILD=ignore")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	change(command)
	if err := command.Start(); err != nil {
		panic(err)
	}
	awaitMark(below, "ready")
}

func spawnChild(folder string) {
	startGrandchild(folder, func(*exec.Cmd) {})
	obeyChild(folder)
}

// leaveChild ends by itself while its grandchild runs.
func leaveChild(folder string) {
	startGrandchild(folder, func(*exec.Cmd) {})
	mark(folder, "ready", "")
}

func grandchildID(t *testing.T, folder string) int {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(folder, "grandchild", "ready"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := strconv.Atoi(string(text))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func longText() string { return strings.Repeat("0123456789abcde\n", 1<<16) }

func talkChild(string) {
	text := longText()
	fmt.Fprint(os.Stdout, text[:len(text)/2])
	fmt.Fprint(os.Stderr, text[len(text)/2:])
}

// engineChild is a container engine: the client waits for the end of a container
// that is only a file, so the end of the client does not end the container.
func engineChild(folder string) {
	switch command := os.Args[2]; command {
	case "run":
		mark(folder, "container", "")
		mark(folder, "ready", "")
		for end := time.Now().Add(childLife); marked(folder, "container") && time.Now().Before(end); {
			time.Sleep(5 * time.Millisecond)
		}
		os.Exit(137)
	case "nothing":
	case "hang":
		time.Sleep(childLife)
	case "refuse":
		fmt.Fprint(os.Stderr, "no such container")
		os.Exit(1)
	case "second-time":
		if !marked(folder, "attempt") {
			mark(folder, "attempt", "")
			os.Exit(1)
		}
		_ = os.Remove(filepath.Join(folder, "container"))
	case "remove":
		_ = os.Remove(filepath.Join(folder, "container"))
	}
}

// containerFolder names the folder with one file for each container of
// namedEngineChild. The commands of a real specification have no such argument.
const containerFolder = "FLOW_CONTAINERS"

// namedEngineChild is an engine that knows its containers by name. Its client
// fails with the code of the engine itself, with or without a new container.
func namedEngineChild(makesContainer bool) {
	folder, name := os.Getenv(containerFolder), os.Args[len(os.Args)-1]
	if os.Args[1] == "rm" {
		_ = os.Remove(filepath.Join(folder, name))
		return
	}
	if makesContainer {
		mark(folder, containerName(os.Args), "")
	}
	fmt.Fprint(os.Stderr, "error of the engine")
	os.Exit(125)
}
