// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
)

const (
	// reasonLines is the part of a log that a reason has when there is no fatal block.
	reasonLines = 10
	// tailBytes is more than the usual size of that part.
	tailBytes = 8 << 10
	// containerCase is the case folder in the messages of a container.
	containerCase = "/work"
)

// rankFolder is the folder of one rank, or of all ranks with collated files.
var rankFolder = regexp.MustCompile(`^processors?\d+(_[\d-]+)?/`)

// programEnd is what is known after the end of one program.
type programEnd struct {
	program string
	exit    foamrun.Exit
	err     error
	logPath string
}

// judgeProgram is Complete only for a program that wrote its log to the end and
// has no fatal block. Both are possible with the exit code 0.
func judgeProgram(end programEnd, folder string, sources casegen.SourceMap) StageReport {
	if end.exit.StoppedBy != "" {
		return StageReport{Outcome: Stopped, Reason: withFault(fmt.Sprintf("%s was stopped (%s)", end.program, end.exit.StoppedBy), end.err)}
	}
	if end.err != nil {
		return failure(withFault(end.program+" did not run correctly", end.err))
	}
	var fatal *foamlog.Fatal
	err := readFile(end.logPath, func(log io.Reader) (err error) {
		fatal, err = foamlog.FindFatal(log)
		return err
	})
	if err != nil {
		return failure(withFault("the log of "+end.program+" cannot be read", err))
	}
	if fatal != nil {
		return fatalReport(end.program, fatal, folder, sources)
	}
	return judgeLastLines(end)
}

func failure(reason string) StageReport { return StageReport{Outcome: Failed, Reason: reason} }

func withFault(reason string, err error) string {
	if err == nil {
		return reason
	}
	return reason + ": " + err.Error()
}

func readFile(path string, read func(io.Reader) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(read(file), file.Close())
}

func fatalReport(program string, fatal *foamlog.Fatal, folder string, sources casegen.SourceMap) StageReport {
	message, _, _ := strings.Cut(fatal.Message, "\n")
	reason := program + " ends with " + fatal.Kind
	if fatal.File != "" {
		reason += " in " + caseRelative(fatal.File, folder)
	}
	return StageReport{Outcome: Failed, Reason: reason + ": " + message, SourceID: nearestSource(fatal.File, folder, sources), Fatal: fatal}
}

// judgeLastLines finds a failure without a fatal block. For a container engine
// that cannot start, for example, the reason is only in the log.
func judgeLastLines(end programEnd) StageReport {
	lines, err := lastLines(end.logPath)
	if err != nil {
		return failure(withFault("the log of "+end.program+" cannot be read", err))
	}
	text := strings.Join(lines, "\n")
	if text == "" {
		text = "the log is empty"
	}
	if end.exit.Code != 0 {
		return failure(fmt.Sprintf("%s ended with the exit code %d: %s", end.program, end.exit.Code, text))
	}
	if !slices.Contains(lines, "End") && !slices.Contains(lines, "Finalising parallel run") {
		return failure(fmt.Sprintf("the log of %s stops before its end: %s", end.program, text))
	}
	return StageReport{Outcome: Complete}
}

// lastLines gives the last lines of a file that are not empty.
func lastLines(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }() // read only: no data can be lost
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	start := max(0, info.Size()-tailBytes)
	raw, err := io.ReadAll(io.NewSectionReader(file, start, tailBytes))
	if err != nil {
		return nil, err
	}
	var lines []string
	for line := range strings.Lines(string(raw)) {
		if text := strings.TrimSpace(line); text != "" {
			lines = append(lines, text)
		}
	}
	return lines[max(0, len(lines)-reasonLines):], nil
}

// nearestSource gives the source of the longest entry of the map that contains the
// place, or "" when the map does not have the place.
func nearestSource(file, folder string, sources casegen.SourceMap) string {
	place := caseRelative(file, folder)
	for ; place != "." && place != "/"; place = path.Dir(place) {
		if source, found := sources[place]; found {
			return source
		}
	}
	return ""
}

// caseRelative removes the case folder and the folder of a rank from a place. A
// native run writes the absolute path, and a container its own folder.
func caseRelative(file, folder string) string {
	place := path.Clean(filepath.ToSlash(file))
	for _, root := range []string{filepath.ToSlash(folder), containerCase} {
		if rest, inside := strings.CutPrefix(place, root+"/"); inside {
			place = rest
			break
		}
	}
	return rankFolder.ReplaceAllString(place, "")
}
