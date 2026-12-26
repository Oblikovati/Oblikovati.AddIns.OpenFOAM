// SPDX-License-Identifier: GPL-3.0-or-later

// Package program starts the programs that the build uses, always with an argument list and
// never through a shell.
package program

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// complaintLimit is the part of the messages of a program that an error repeats. The end of
// the messages has the reason.
const complaintLimit = 2000

// Command is one start of a program.
type Command struct {
	Folder      string
	Environment []string // "NAME=value" in addition to the variables of this process
	Argv        []string // the program and its arguments
}

// String is the command for a message. It has no variables, because they can be secret.
//
//	line := program.Command{Argv: []string{"git", "status"}}.String() // "git status"
func (c Command) String() string { return strings.Join(c.Argv, " ") }

// Runner starts programs and waits for their end.
type Runner interface {
	// Output gives the standard output. The messages of the program are in the error.
	Output(ctx context.Context, command Command) (string, error)
	// Show lets a person read the output while the program runs.
	Show(ctx context.Context, command Command) error
}

// System is the Runner that starts real programs. Shown gets the output of Show.
//
//	runner := program.System{Shown: os.Stderr}
//	revision, err := runner.Output(ctx, program.Command{Argv: []string{"git", "rev-parse", "HEAD"}})
type System struct{ Shown io.Writer }

// Output implements Runner.
//
//	revision, err := system.Output(ctx, program.Command{Argv: []string{"git", "rev-parse", "HEAD"}})
func (s System) Output(ctx context.Context, command Command) (string, error) {
	started, err := prepare(ctx, command)
	if err != nil {
		return "", err
	}
	var output, complaints bytes.Buffer
	started.Stdout, started.Stderr = &output, &complaints
	if err := started.Run(); err != nil {
		return output.String(), fmt.Errorf("%s: %w: %s", command, err, endOf(complaints.String()))
	}
	return output.String(), nil
}

// Show implements Runner.
//
//	err := system.Show(ctx, program.Command{Argv: []string{"go", "test", "./..."}})
func (s System) Show(ctx context.Context, command Command) error {
	started, err := prepare(ctx, command)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(s.Shown, "+ %s\n", command)
	started.Stdout, started.Stderr = s.Shown, s.Shown
	if err := started.Run(); err != nil {
		return fmt.Errorf("%s: %w: its messages are above", command, err)
	}
	return nil
}

func prepare(ctx context.Context, command Command) (*exec.Cmd, error) {
	if len(command.Argv) == 0 {
		return nil, fmt.Errorf("command %q: expected a program and its arguments", command.Argv)
	}
	started := exec.CommandContext(ctx, command.Argv[0], command.Argv[1:]...)
	started.Dir = command.Folder
	started.Env = append(os.Environ(), command.Environment...)
	return started, nil
}

func endOf(complaints string) string {
	complaints = strings.TrimSpace(complaints)
	if len(complaints) > complaintLimit {
		complaints = "… " + strings.ToValidUTF8(complaints[len(complaints)-complaintLimit:], "")
	}
	return complaints
}
