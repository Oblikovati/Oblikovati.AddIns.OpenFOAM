// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// maxLineBytes is the part of a line that the readers see. The rest of a longer
// line is skipped, thus the memory for a log has a limit.
const maxLineBytes = 64 << 10

// forEachLine gives each complete line of a log without its end, until visit is
// false. A last line without its end is from a cut log: a number or a path in it
// can look right and be wrong, thus visit does not get it.
func forEachLine(log io.Reader, visit func(line string) bool) error {
	return forEachLineAndRest(log, func(line string, cut bool) bool { return cut || visit(line) })
}

// forEachLineAndRest also gives a last line without its end, with cut true. Use
// such a line only as text for a person.
func forEachLineAndRest(log io.Reader, visit func(line string, cut bool) bool) error {
	reader := bufio.NewReaderSize(log, maxLineBytes)
	for {
		line, err := readLine(reader)
		if errors.Is(err, io.EOF) && line == "" {
			return nil
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("read log: %w", err)
		}
		if !visit(strings.TrimRight(line, "\r\n"), errors.Is(err, io.EOF)) {
			return nil
		}
	}
}

func readLine(reader *bufio.Reader) (string, error) {
	chunk, err := reader.ReadSlice('\n')
	line := string(chunk) // the next read changes chunk
	for errors.Is(err, bufio.ErrBufferFull) {
		_, err = reader.ReadSlice('\n')
	}
	return line, err
}
