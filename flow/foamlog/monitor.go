// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"math"
	"os"
	"strconv"
	"strings"
)

// Row is one line of a monitor file. A value that is text, such as a solver name
// or N/A, is NaN, thus each value stays in its column.
type Row struct {
	Time   float64
	Values []float64 // a vector gives three values
}

// Tail reads a monitor file while the solver writes it.
type Tail struct {
	path     string
	offset   int64       // the end of the last complete line that was read
	file     fs.FileInfo // the file of the last call, or nil
	consumed hash.Hash   // of the bytes up to offset
}

// NewTail reads the file at path from its start. The file need not exist yet.
//
//	tail := foamlog.NewTail(filepath.Join(folder, "postProcessing/residuals/0/solverInfo.dat"))
func NewTail(path string) *Tail {
	return &Tail{path: path, consumed: sha256.New()}
}

// Next gives the complete rows that are new since the last call. After a new
// start of the solver it gives the rows from the start of the file.
//
//	rows, err := tail.Next()
func (t *Tail) Next() ([]Row, error) {
	file, err := os.Open(t.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open monitor file: %w", err)
	}
	defer func() { _ = file.Close() }() // read only: no data can be lost
	if err := t.resume(file); err != nil {
		return nil, fmt.Errorf("read monitor file %q: %w", t.path, err)
	}
	return t.consume(bufio.NewReader(file))
}

// resume puts file at the first byte that was not read. That is byte 0 for
// another file, and for a file that does not start with the bytes that were read.
func (t *Tail) resume(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	same, err := t.sameRun(file, info)
	if err != nil {
		return err
	}
	if !same {
		t.offset, t.consumed = 0, sha256.New()
	}
	t.file = info
	_, err = file.Seek(t.offset, io.SeekStart)
	return err
}

// sameRun compares all bytes that were read, through their hash. A solver that
// starts again can write an equal header and equal last line in the same file,
// thus a part of the bytes is not enough. When all of them are equal, the rows
// that Next gave are rows of this file, and reading on is correct.
func (t *Tail) sameRun(file io.ReaderAt, info fs.FileInfo) (bool, error) {
	if t.file != nil && !os.SameFile(t.file, info) {
		return false, nil
	}
	now := sha256.New()
	n, err := io.Copy(now, io.NewSectionReader(file, 0, t.offset))
	if err != nil {
		return false, err
	}
	return n == t.offset && bytes.Equal(now.Sum(nil), t.consumed.Sum(nil)), nil
}

// consume reads all complete lines. It goes on after a bad line, and gives the
// error of the first one with the rows.
func (t *Tail) consume(reader *bufio.Reader) (rows []Row, firstBad error) {
	for {
		line, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return rows, firstBad // the solver has not ended this line
		}
		if err != nil {
			return rows, fmt.Errorf("read monitor file %q: %w", t.path, err)
		}
		t.advance(line)
		row, ok, err := parseRow(string(line))
		if err != nil && firstBad == nil {
			firstBad = fmt.Errorf("monitor file %q: %w", t.path, err)
		}
		if ok {
			rows = append(rows, row)
		}
	}
}

func (t *Tail) advance(line []byte) {
	t.offset += int64(len(line))
	_, _ = t.consumed.Write(line) // a hash.Hash gives no write error
}

// parseRow is not ok for comments, empty lines, and bad lines.
func parseRow(line string) (row Row, ok bool, err error) {
	if strings.HasPrefix(line, "#") {
		return Row{}, false, nil
	}
	fields := strings.Fields(strings.NewReplacer("(", " ", ")", " ").Replace(line))
	if len(fields) == 0 {
		return Row{}, false, nil
	}
	time, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return Row{}, false, fmt.Errorf("row %q: expected a number as the time", strings.TrimSpace(line))
	}
	return Row{Time: time, Values: parseValues(fields[1:])}, true, nil
}

func parseValues(fields []string) []float64 {
	values := make([]float64, len(fields))
	for i, field := range fields {
		value, err := strconv.ParseFloat(field, 64)
		if err != nil {
			value = math.NaN()
		}
		values[i] = value
	}
	return values
}

// Columns gives the names of the value columns from the "# Time" line, without
// the time. A vector column has one name and three values in a Row.
//
//	names, err := foamlog.Columns(path) // names[i] is the name of Row.Values[i]
func Columns(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open monitor file: %w", err)
	}
	defer func() { _ = file.Close() }() // read only: no data can be lost
	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read monitor file %q: %w", path, err)
		}
		if err != nil || !strings.HasPrefix(line, "#") {
			return nil, fmt.Errorf("monitor file %q: line %q: expected a complete \"# Time\" line before the rows", path, line)
		}
		if names, ok := columnNames(line); ok {
			return names, nil
		}
	}
}

// columnNames splits at tabs and at spaces. A name such as
// "areaAverage(L0001) of p" has spaces and is one name.
func columnNames(line string) (names []string, ok bool) {
	rest := strings.TrimSpace(strings.TrimPrefix(line, "#"))
	rest, ok = strings.CutPrefix(rest, "Time")
	if !ok || (rest != "" && !strings.ContainsAny(rest[:1], " \t")) {
		return nil, false
	}
	for _, group := range strings.Split(rest, "\t") {
		if strings.Contains(group, " of ") {
			names = append(names, strings.TrimSpace(group))
			continue
		}
		names = append(names, strings.Fields(group)...)
	}
	return names, true
}
