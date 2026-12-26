// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	noRank = -1
	noList = -1
	// maxListItems is the part of a list of valid entries that a message keeps.
	maxListItems = 40
	// maxMessageLines limits a block that has no end, as in a cut log.
	maxMessageLines = 100
)

var fileLine = regexp.MustCompile(`^file: (.*?)(?: (?:at|from) line(?: (\d+))?.*|\.)?$`)

// fatalBlock is one fatal block while its lines come in.
type fatalBlock struct {
	fatal Fatal
	rank  int
	lines []string
	items int // lines in the current list, or noList
	cut   int // lines that are not kept
	done  bool
}

// add takes one line. The message ends before "file:" or "From". A cut line
// gives no file: its path or line number can be incomplete.
func (b *fatalBlock) add(text string, cut bool) {
	switch {
	case b.done:
	case strings.HasPrefix(text, "file: "):
		if !cut {
			b.locate(strings.TrimSpace(text))
		}
		b.done = true
	case strings.HasPrefix(text, "    From "):
		b.done = true
	case isExitNotice(text): // a block without "From" has this line after it
	default:
		b.keep(strings.TrimRight(text, " "))
	}
}

// locate reads the file line. OpenFOAM names a text in memory "stream", which
// is no file that a user can open.
func (b *fatalBlock) locate(text string) {
	found := fileLine.FindStringSubmatch(text)
	if found == nil || found[1] == "stream" || strings.HasPrefix(found[1], "stream/") {
		return
	}
	b.fatal.File, b.fatal.Line = found[1], atoiOrZero(found[2])
}

// atoiOrZero is for text that a pattern has limited to digits, or left empty.
func atoiOrZero(digits string) int {
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return n
}

func (b *fatalBlock) keep(line string) {
	switch {
	case line == "(":
		b.items = 0
	case line == ")" && b.items != noList:
		b.noteCut()
		b.items = noList
	case b.items != noList:
		b.items++
	}
	if b.items > maxListItems || (len(b.lines) >= maxMessageLines && line != ")") {
		b.cut++
		return
	}
	b.lines = append(b.lines, line)
}

func (b *fatalBlock) noteCut() {
	if b.cut > 0 {
		b.lines = append(b.lines, fmt.Sprintf("... %d lines cut", b.cut))
		b.cut = 0
	}
}

func (b *fatalBlock) finish() *Fatal {
	b.noteCut()
	b.fatal.Message = strings.Trim(strings.Join(b.lines, "\n"), "\n")
	return &b.fatal
}

// isExitNotice is true for the line that a program writes when it stops. It can
// come from another rank, thus it does not end a block.
func isExitNotice(text string) bool {
	return text == "FOAM exiting" || text == "FOAM parallel run exiting" || text == "FOAM aborting"
}
