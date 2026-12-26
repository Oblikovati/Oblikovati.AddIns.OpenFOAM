// SPDX-License-Identifier: GPL-3.0-or-later

package addin

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"fmt"
)

// The places of two numbers in the export directory of a PE file. The package debug/pe does not
// read this directory.
const (
	nameCountPlace  = 24
	nameTablePlace  = 32
	directoryLength = 40
	nameLimit       = 1 << 16 // more than each library has; a broken file can have any number
)

func windowsExports(path string) ([]string, error) {
	file, err := pe.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }() // read only
	header, is64 := file.OptionalHeader.(*pe.OptionalHeader64)
	if !is64 {
		return nil, fmt.Errorf("the file has the header %T, expected a 64-bit library with %T", file.OptionalHeader, header)
	}
	directory, err := bytesAt(file, header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_EXPORT].VirtualAddress)
	if err != nil {
		return nil, err
	}
	return exportedNames(file, directory)
}

// bytesAt gives the bytes from an address of the loaded library to the end of its section.
func bytesAt(file *pe.File, address uint32) ([]byte, error) {
	for _, section := range file.Sections {
		if address < section.VirtualAddress || address-section.VirtualAddress >= section.Size {
			continue
		}
		content, err := section.Data()
		if err != nil {
			return nil, fmt.Errorf("section %s: %w", section.Name, err)
		}
		return content[address-section.VirtualAddress:], nil
	}
	return nil, fmt.Errorf("the address %#x is in no section, expected an address in one of the %d sections", address, len(file.Sections))
}

func exportedNames(file *pe.File, directory []byte) ([]string, error) {
	if len(directory) < directoryLength {
		return nil, fmt.Errorf("the export directory has %d bytes, expected %d or more", len(directory), directoryLength)
	}
	count := binary.LittleEndian.Uint32(directory[nameCountPlace:])
	table, err := bytesAt(file, binary.LittleEndian.Uint32(directory[nameTablePlace:]))
	if err != nil {
		return nil, err
	}
	if count > nameLimit || len(table) < 4*int(count) {
		return nil, fmt.Errorf("the export directory has %d names in %d bytes, expected 4 bytes for each", count, len(table))
	}
	return namesIn(file, table[:4*count])
}

// namesIn reads the text to which each address of the table points.
func namesIn(file *pe.File, table []byte) ([]string, error) {
	var names []string
	for i := range len(table) / 4 {
		text, err := bytesAt(file, binary.LittleEndian.Uint32(table[4*i:]))
		if err != nil {
			return nil, err
		}
		name, _, _ := bytes.Cut(text, []byte{0})
		names = append(names, string(name))
	}
	return names, nil
}
