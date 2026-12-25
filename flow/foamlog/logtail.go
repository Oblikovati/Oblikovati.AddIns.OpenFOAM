// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
)

// logBacklog is the largest part of a log that one call of Next reads. It is more than 500
// lines, and a window shows no more.
const logBacklog = 256 << 10

// LogTail reads the lines of a log while a program writes it.
type LogTail struct {
	path   string
	offset int64 // the end of the last complete line that was read
}

// NewLogTail reads the log at path from its start. The file need not exist yet.
//
//	tail := foamlog.NewLogTail(filepath.Join(folder, "log.simpleFoam"))
func NewLogTail(path string) *LogTail { return &LogTail{path: path} }

// Next gives the complete lines that are new since the last call. When the program wrote more
// than 256 KiB, it gives only the newest lines. The lines are for a person: a byte that is no
// text is a "?".
//
//	lines, err := tail.Next()
func (t *LogTail) Next() ([]string, error) {
	file, err := os.Open(t.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	defer func() { _ = file.Close() }() // read only: no data can be lost
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("read log: %w", err)
	}
	if info.IsDir() { // Windows opens a folder and gives it the size 0
		return nil, fmt.Errorf("read log: %s is a folder, expected a file", t.path)
	}
	return t.read(file, info.Size())
}

func (t *LogTail) read(file io.ReaderAt, size int64) ([]string, error) {
	if size < t.offset { // a new run replaced the file
		t.offset = 0
	}
	from := max(t.offset, size-logBacklog)
	part, err := io.ReadAll(io.NewSectionReader(file, from, size-from))
	if err != nil {
		return nil, fmt.Errorf("read log: %w", err)
	}
	complete := part[:bytes.LastIndexByte(part, '\n')+1]
	if from > t.offset { // the part starts in the middle of a line
		_, complete, _ = bytes.Cut(complete, []byte("\n"))
	}
	t.offset = from + int64(bytes.LastIndexByte(part, '\n')+1)
	return linesOf(complete), nil
}

func linesOf(text []byte) []string {
	var lines []string
	for line := range strings.Lines(strings.ToValidUTF8(string(text), "?")) {
		lines = append(lines, strings.TrimRight(line, "\r\n"))
	}
	return lines
}
