// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/study"
)

const (
	// reasonLines is the part of a log that a reason has when there is no fatal block.
	reasonLines = 10
	// tailBytes is more than the usual size of that part.
	tailBytes = 8 << 10
)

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
		return ofRun(StageReport{Outcome: Stopped, Reason: fmt.Sprintf("%s was stopped (%s)", end.program, end.exit.StoppedBy)}, end.err)
	}
	if end.err != nil {
		return ofRun(failure(end.program+" did not run correctly"), end.err)
	}
	var fatal *foamlog.Fatal
	err := readFile(end.logPath, func(log io.Reader) (err error) {
		fatal, err = foamlog.FindFatal(log)
		return err
	})
	if err != nil {
		return faulted("the log of "+end.program+" cannot be read", err)
	}
	if fatal != nil {
		return fatalReport(end.program, fatal, folder, sources)
	}
	return judgeLastLines(end)
}

func failure(reason string) StageReport { return StageReport{Outcome: Failed, Reason: reason} }

// faulted is a failure with the text of an error as its detail.
func faulted(reason string, err error) StageReport {
	report := failure(reason)
	report.Detail = err.Error()
	return report
}

// staysReason tells what a lock file that stays means.
const staysReason = ", and a program of this run can still run: the lock file of the study stays, and the next start of this study ends the program first"

// ofRun adds the fault of the runner, which can be nil.
func ofRun(report StageReport, fault error) StageReport {
	if errors.Is(fault, foamrun.ErrStillRuns) {
		report.Reason += staysReason
	}
	if fault != nil {
		report.addDetail(fault.Error())
	}
	return report
}

func readFile(path string, read func(io.Reader) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(read(file), file.Close())
}

// fatalReport names the file of the fault in the reason only when it is in the case.
func fatalReport(program string, fatal *foamlog.Fatal, folder string, sources casegen.SourceMap) StageReport {
	message, _, _ := strings.Cut(fatal.Message, "\n")
	report := failure(program + " ends with " + fatal.Kind)
	report.Detail, report.Fatal = message, fatal
	report.Source = nearestSource(fatal.File, folder, sources)
	if fatal.File == "" {
		return report
	}
	if place := foamrun.CaseRelative(fatal.File, folder); inCase(place) {
		report.Reason += " in " + place
	} else {
		report.Detail = "in " + place + ": " + message
	}
	return report
}

// inCase tells if a place from a log is a name in the case, and no path of the computer.
func inCase(place string) bool { return filepath.IsLocal(filepath.FromSlash(place)) }

// judgeLastLines finds a failure without a fatal block. For a container engine
// that cannot start, for example, the reason is only in the log.
func judgeLastLines(end programEnd) StageReport {
	lines, err := lastLines(end.logPath)
	if err != nil {
		return faulted("the log of "+end.program+" cannot be read", err)
	}
	if end.exit.Code != 0 {
		return ofLog(fmt.Sprintf("%s ended with the exit code %d", end.program, end.exit.Code), lines)
	}
	if !slices.Contains(lines, "End") && !slices.Contains(lines, "Finalising parallel run") {
		return ofLog(fmt.Sprintf("the log of %s stops before its end", end.program), lines)
	}
	return StageReport{Outcome: Complete}
}

// ofLog is a failure with the end of a log as its detail.
func ofLog(reason string, lines []string) StageReport {
	if len(lines) == 0 {
		return failure(reason + ": the log is empty")
	}
	report := failure(reason)
	report.Detail = strings.Join(lines, "\n")
	return report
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
// place, or nil when the map does not have the place.
func nearestSource(file, folder string, sources casegen.SourceMap) *study.Source {
	place := foamrun.CaseRelative(file, folder)
	for ; place != "." && place != "/"; place = path.Dir(place) {
		if source, found := sources[place]; found {
			return &source
		}
	}
	return nil
}
