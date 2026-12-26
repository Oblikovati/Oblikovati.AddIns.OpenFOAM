// SPDX-License-Identifier: GPL-3.0-or-later

// Package foamlog reads what OpenFOAM programs write: logs and monitor files.
package foamlog

import (
	"io"
	"regexp"
	"slices"
	"strings"
)

// Fatal is the fatal block of a log.
type Fatal struct {
	Kind    string `json:"kind"`    // "FATAL ERROR" or "FATAL IO ERROR"
	Message string `json:"message"` // without rank prefixes, lines joined with "\n"
	File    string `json:"file"`    // the dictionary that the error names, or empty
	Line    int    `json:"line"`    // the first line in File, or 0
}

const (
	fatalHeader = "--> FOAM FATAL "
	// maxBlocks is more than the number of ranks of one failure.
	maxBlocks = 1024
)

var rankPrefix = regexp.MustCompile(`^\[(\d+)\] ?`)

// FindFatal gives the fatal block of the first failure in a log, and nil when the
// log has none. A log can end normally and have a fatal block. When several ranks
// print the failure, the block that names a file has priority.
//
//	fatal, err := foamlog.FindFatal(logFile)
func FindFatal(log io.Reader) (*Fatal, error) {
	collected := &fatalCollector{}
	if err := forEachLineAndRest(log, collected.visit); err != nil {
		return nil, err
	}
	return collected.result(), nil
}

// fatalCollector sorts the lines of one failure into one block for each rank. The
// ranks of a parallel run write at the same time, thus their blocks are mixed.
type fatalCollector struct {
	blocks []*fatalBlock
	last   *fatalBlock // gets the lines that have no rank prefix
}

func (c *fatalCollector) visit(line string, cut bool) bool {
	rank, text := splitRank(line)
	if at := strings.Index(text, fatalHeader); at >= 0 {
		c.open(rank, text[at:])
		return len(c.blocks) < maxBlocks
	}
	if len(c.blocks) > 0 && endsFailure(text) {
		return false
	}
	if block := c.blockFor(rank, text); block != nil {
		block.add(text, cut)
		c.last = block
	}
	return true
}

// endsFailure is true for a line after which no rank adds to the same failure.
func endsFailure(text string) bool {
	return text == "End" || strings.HasPrefix(text, "Time = ") ||
		strings.HasPrefix(text, "----------") || strings.HasPrefix(text, "MPI_ABORT was invoked")
}

// splitRank removes all rank prefixes and gives the first rank, or -1.
func splitRank(line string) (rank int, text string) {
	rank = noRank
	for strings.HasPrefix(line, "[") {
		found := rankPrefix.FindStringSubmatch(line)
		if found == nil {
			break
		}
		if rank == noRank {
			rank = atoiOrZero(found[1])
		}
		line = line[len(found[0]):]
	}
	return rank, line
}

func (c *fatalCollector) open(rank int, header string) {
	kind := "FATAL ERROR"
	if strings.HasPrefix(header, fatalHeader+"IO ") {
		kind = "FATAL IO ERROR"
	}
	c.last = &fatalBlock{fatal: Fatal{Kind: kind}, rank: rank, items: noList}
	c.blocks = append(c.blocks, c.last)
}

// blockFor gives the open block of a rank. A header can lose its prefix to another
// rank, thus the first line with text gives such a block its rank.
func (c *fatalCollector) blockFor(rank int, text string) *fatalBlock {
	if rank == noRank {
		return c.last
	}
	if block := c.openBlock(rank); block != nil || text == "" {
		return block
	}
	block := c.openBlock(noRank)
	if block != nil {
		block.rank = rank
	}
	return block
}

func (c *fatalCollector) openBlock(rank int) *fatalBlock {
	at := slices.IndexFunc(c.blocks, func(b *fatalBlock) bool { return b.rank == rank && !b.done })
	if at < 0 {
		return nil
	}
	return c.blocks[at]
}

func (c *fatalCollector) result() *Fatal {
	if len(c.blocks) == 0 {
		return nil
	}
	at := slices.IndexFunc(c.blocks, func(b *fatalBlock) bool { return b.fatal.File != "" })
	if at < 0 {
		at = max(0, slices.IndexFunc(c.blocks, func(b *fatalBlock) bool { return len(b.lines) > 0 }))
	}
	return c.blocks[at].finish()
}
