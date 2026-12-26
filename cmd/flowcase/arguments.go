// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"

	"oblikovati.org/flow/flow/casegen"
)

// arguments are the files and flags of one command line.
type arguments struct {
	files          []string
	ranks          int
	runtime, store string // empty without the flag
	planes         []casegen.PlaneSample
	streamlines    []casegen.StreamlineSample
	forces         []casegen.ForceSample
}

// onceFlag refuses a second value and an empty one, which would have no effect.
type onceFlag struct{ value string }

// String is the value of the flag.
func (f *onceFlag) String() string { return f.value }

// Set takes the one value of the flag.
func (f *onceFlag) Set(value string) error {
	if f.value != "" {
		return errors.New("the flag is given two times, expected one time")
	}
	if value == "" {
		return errors.New("the value is empty, expected a value")
	}
	f.value = value
	return nil
}

func parseLine(line []string) (command, arguments, error) {
	if len(line) == 0 {
		return command{}, arguments{}, errors.New("got no arguments, expected a command")
	}
	if slices.Contains([]string{"help", "-h", "-help", "--help"}, line[0]) {
		return command{}, arguments{}, flag.ErrHelp
	}
	chosen, known := commandNamed(line[0])
	if !known {
		return command{}, arguments{}, fmt.Errorf("command %q: expected runtimes, check, export, run, or sample", line[0])
	}
	args, err := parseArguments(chosen, line[1:])
	if err == nil && len(args.files) != chosen.files {
		err = fmt.Errorf("%s: got %d files %q, expected %d files", line[0], len(args.files), args.files, chosen.files)
	}
	return chosen, args, err
}

// parseArguments accepts only the flags of the command, at each place.
func parseArguments(chosen command, line []string) (arguments, error) {
	var ranksFlag, runtime, store onceFlag
	var planes planeFlag
	var streamlines streamlineFlag
	var forces forceFlag
	values := map[string]flag.Value{
		"ranks": &ranksFlag, "runtime": &runtime, "store": &store,
		"plane": &planes, "streamlines": &streamlines, "force": &forces,
	}
	set := flag.NewFlagSet("flowcase", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	for _, name := range chosen.flags {
		set.Var(values[name], name, "")
	}
	files, err := parseMixed(set, line)
	if err != nil {
		return arguments{}, err
	}
	ranks, err := parseRanks(ranksFlag.value)
	return arguments{files, ranks, runtime.value, store.value, planes.planes, streamlines.sets, forces.groups}, err
}

// parseMixed goes on after each file, because package flag stops there. After
// "--" each argument is a file.
func parseMixed(set *flag.FlagSet, line []string) ([]string, error) {
	var files []string
	for {
		if err := set.Parse(line); err != nil {
			return nil, err
		}
		rest := set.Args()
		parsed := len(line) - len(rest)
		if len(rest) == 0 || (parsed > 0 && line[parsed-1] == "--") {
			return append(files, rest...), nil
		}
		files, line = append(files, rest[0]), rest[1:]
	}
}

func parseRanks(value string) (int, error) {
	if value == "" {
		return 1, nil
	}
	ranks, err := strconv.Atoi(value)
	if err != nil || ranks < 1 {
		return 0, fmt.Errorf("-ranks: ranks is %s, expected a whole number of 1 or more", value)
	}
	return ranks, nil
}
