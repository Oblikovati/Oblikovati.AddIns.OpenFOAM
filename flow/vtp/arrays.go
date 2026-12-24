// SPDX-License-Identifier: GPL-3.0-or-later

package vtp

// This file decodes the DataArray elements: ASCII numbers and base64 blocks.

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// codec decodes the arrays of one file.
type codec struct {
	order      binary.ByteOrder
	headerSize int
	appended   string
}

func newCodec(file vtkFile) (codec, error) {
	if err := checkFile(file); err != nil {
		return codec{}, err
	}
	orders := map[string]binary.ByteOrder{"": binary.LittleEndian,
		"LittleEndian": binary.LittleEndian, "BigEndian": binary.BigEndian}
	sizes := map[string]int{"": 4, "UInt32": 4, "UInt64": 8}
	c := codec{order: orders[file.ByteOrder], headerSize: sizes[file.HeaderType]}
	if c.order == nil {
		return c, fmt.Errorf("byte_order %q, expected LittleEndian or BigEndian", file.ByteOrder)
	}
	if c.headerSize == 0 {
		return c, fmt.Errorf("header_type %q, expected UInt32 or UInt64", file.HeaderType)
	}
	return c.withAppended(file.Appended)
}

func (c codec) withAppended(data *vtkAppended) (codec, error) {
	if data == nil {
		return c, nil
	}
	if data.Encoding != "base64" {
		return c, fmt.Errorf("AppendedData encoding %q, expected base64", data.Encoding)
	}
	text, marked := strings.CutPrefix(withoutSpace(data.Text), "_")
	if !marked {
		return c, fmt.Errorf("AppendedData starts with %.8q, expected \"_\"", text)
	}
	c.appended = text
	return c, nil
}

func withoutSpace(text string) string {
	return strings.Join(strings.Fields(text), "")
}

// tuples decodes an array and checks that it has count tuples. The check
// finds a cut array even when the XML is complete.
func (c codec) tuples(a vtkArray, count, components int) ([]float64, error) {
	values, err := c.numbers(a)
	if err != nil {
		return nil, fmt.Errorf("array %s: %w", a.Name, err)
	}
	if len(values)%components != 0 || len(values)/components != count {
		return nil, fmt.Errorf("array %s has %d values, expected %d tuples of %d", a.Name, len(values), count, components)
	}
	return values, nil
}

func (c codec) numbers(a vtkArray) ([]float64, error) {
	switch a.Format {
	case "ascii":
		return parseASCII(a.Text)
	case "binary":
		return c.inline(a, withoutSpace(a.Text))
	case "appended":
		return c.appendedAt(a.Type, a.Offset)
	}
	return nil, fmt.Errorf("format %q, expected ascii, binary, or appended", a.Format)
}

func parseASCII(text string) ([]float64, error) {
	tokens := strings.Fields(text)
	values := make([]float64, len(tokens))
	for i, token := range tokens {
		// C++ streams print a NaN with its sign bit as "-nan"; ParseFloat
		// accepts no sign on NaN.
		if strings.EqualFold(token, "-nan") {
			token = "nan"
		}
		value, err := strconv.ParseFloat(token, 64)
		if err != nil {
			return nil, fmt.Errorf("value %q, expected a number", token)
		}
		values[i] = value
	}
	return values, nil
}

// inline decodes an inline array: the whole text is one base64 stream of the
// byte count and the bytes.
func (c codec) inline(a vtkArray, text string) ([]float64, error) {
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, fmt.Errorf("block of %d characters, expected base64: %w", len(text), err)
	}
	if len(raw) < c.headerSize {
		return nil, fmt.Errorf("block header of %d bytes, expected %d", len(raw), c.headerSize)
	}
	size, payload := c.unsigned(raw[:c.headerSize]), raw[c.headerSize:]
	if size != uint64(len(payload)) && !overstatedByWriter(a, size, len(payload)) {
		return nil, fmt.Errorf("block header gives %d bytes, expected the %d bytes that follow", size, len(payload))
	}
	return c.convert(a.Type, payload)
}

// overstatedByWriter reports a defect of the OpenFOAM v2512 line and surface
// writers, seen with the v2512 image: the header of an inline connectivity
// array is the byte count times the size of one value. ParaView reads these
// files because it takes only the values that it needs. The tuple count still
// finds a short array. The v2612 source computes the header correctly.
func overstatedByWriter(a vtkArray, size uint64, actual int) bool {
	return a.Name == "connectivity" && size == uint64(actual)*uint64(numberTypes[a.Type].size)
}

func (c codec) appendedAt(kind, offset string) ([]float64, error) {
	start, err := strconv.Atoi(offset)
	if err != nil || start < 0 || start > len(c.appended) {
		return nil, fmt.Errorf("offset %q, expected 0 to %d", offset, len(c.appended))
	}
	payload, _, err := c.block(c.appended[start:])
	if err != nil {
		return nil, err
	}
	return c.convert(kind, payload)
}

// block decodes one appended block at the start of text: a byte count of
// headerSize bytes and that number of bytes, encoded as one stream. It also
// returns the number of characters of the block.
func (c codec) block(text string) (payload []byte, used int, err error) {
	head := base64.StdEncoding.EncodedLen(c.headerSize)
	if len(text) < head {
		return nil, 0, fmt.Errorf("block header of %d characters, expected %d", len(text), head)
	}
	header, err := base64.StdEncoding.DecodeString(text[:head])
	if err != nil || len(header) < c.headerSize {
		return nil, 0, fmt.Errorf("block header %q, expected base64", text[:head])
	}
	size := c.unsigned(header[:c.headerSize])
	if size > uint64(len(text)) || base64.StdEncoding.EncodedLen(c.headerSize+int(size)) > len(text) {
		return nil, 0, fmt.Errorf("block of %d bytes in %d characters, expected a complete block", size, len(text))
	}
	used = base64.StdEncoding.EncodedLen(c.headerSize + int(size))
	raw, err := base64.StdEncoding.DecodeString(text[:used])
	if err != nil || len(raw) != c.headerSize+int(size) {
		return nil, 0, fmt.Errorf("block of %d bytes, expected base64 of that length", size)
	}
	return raw[c.headerSize:], used, nil
}

// unsigned reads an unsigned integer of 1, 2, 4, or 8 bytes.
func (c codec) unsigned(b []byte) uint64 {
	switch len(b) {
	case 1:
		return uint64(b[0])
	case 2:
		return uint64(c.order.Uint16(b))
	case 4:
		return uint64(c.order.Uint32(b))
	}
	return c.order.Uint64(b)
}

// numberType is the binary form of one VTK data type.
type numberType struct {
	size  int
	value func(bits uint64) float64
}

func unsignedValue(bits uint64) float64 { return float64(bits) }

var numberTypes = map[string]numberType{
	"Int8":    {1, func(b uint64) float64 { return float64(int8(b)) }},
	"UInt8":   {1, unsignedValue},
	"Int16":   {2, func(b uint64) float64 { return float64(int16(b)) }},
	"UInt16":  {2, unsignedValue},
	"Int32":   {4, func(b uint64) float64 { return float64(int32(b)) }},
	"UInt32":  {4, unsignedValue},
	"Int64":   {8, func(b uint64) float64 { return float64(int64(b)) }},
	"UInt64":  {8, unsignedValue},
	"Float32": {4, func(b uint64) float64 { return float64(math.Float32frombits(uint32(b))) }},
	"Float64": {8, math.Float64frombits},
}

func (c codec) convert(kind string, payload []byte) ([]float64, error) {
	t, known := numberTypes[kind]
	if !known {
		return nil, fmt.Errorf("type %q, expected Int8 to UInt64, Float32, or Float64", kind)
	}
	if len(payload)%t.size != 0 {
		return nil, fmt.Errorf("block of %d bytes, expected a multiple of %d for %s", len(payload), t.size, kind)
	}
	values := make([]float64, len(payload)/t.size)
	for i := range values {
		values[i] = t.value(c.unsigned(payload[i*t.size : (i+1)*t.size]))
	}
	return values, nil
}
