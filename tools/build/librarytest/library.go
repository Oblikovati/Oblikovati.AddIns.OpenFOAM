// SPDX-License-Identifier: GPL-3.0-or-later

// Package librarytest makes very small libraries of each system for the tests of the build.
// They have only the parts from which the exported functions are read.
package librarytest

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"strings"
)

// Of makes a library of a system (GOOS) that exports the functions, and the empty start of a
// WebAssembly module for "js".
//
//	raw := librarytest.Of("windows", "ObkFree")
func Of(system string, functions ...string) []byte {
	switch system {
	case "windows":
		return windowsLibrary(functions)
	case "darwin":
		return macLibrary(functions)
	case "js":
		return []byte("\x00asm\x01\x00\x00\x00")
	}
	return linuxLibrary(functions)
}

// joined puts values one after the other as they are in a file of a small-endian system.
func joined(parts ...any) []byte { //nolint:forbidigo // binary.Write takes values of each type
	var raw bytes.Buffer
	for _, part := range parts {
		if err := binary.Write(&raw, binary.LittleEndian, part); err != nil {
			panic(err)
		}
	}
	return raw.Bytes()
}

// namesTable has a zero byte before the first name and after each name.
func namesTable(prefix string, names []string) (table string, places []uint32) {
	table = "\x00"
	for _, name := range names {
		places = append(places, uint32(len(table)))
		table += prefix + name + "\x00"
	}
	return table, places
}

func linuxLibrary(functions []string) []byte {
	const header, section = 64, 64
	table, places := namesTable("", append([]string{"imported"}, functions...))
	symbols := joined(elf.Sym64{}, elf.Sym64{Name: places[0], Info: elf.ST_INFO(elf.STB_GLOBAL, elf.STT_FUNC)})
	for _, place := range places[1:] {
		symbols = append(symbols, joined(elf.Sym64{Name: place, Info: elf.ST_INFO(elf.STB_GLOBAL, elf.STT_FUNC), Shndx: 1})...)
	}
	names := "\x00.dynsym\x00.dynstr\x00"
	first := uint64(header + 3*section)
	second := first + uint64(len(symbols))
	ident := [elf.EI_NIDENT]byte{0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)}
	return joined(
		elf.Header64{Ident: ident, Type: uint16(elf.ET_DYN), Machine: uint16(elf.EM_X86_64), Version: 1, Shoff: header,
			Ehsize: header, Shentsize: section, Shnum: 3, Shstrndx: 2},
		elf.Section64{},
		elf.Section64{Name: 1, Type: uint32(elf.SHT_DYNSYM), Off: first, Size: uint64(len(symbols)), Link: 2, Entsize: elf.Sym64Size},
		elf.Section64{Name: 9, Type: uint32(elf.SHT_STRTAB), Off: second, Size: uint64(len(table) + len(names))},
		symbols, []byte(table+names))
}

func macLibrary(functions []string) []byte {
	const header, command = 32, 24
	table, places := namesTable("_", append([]string{"imported"}, functions...))
	symbols := joined(macho.Nlist64{Name: places[0], Type: 0x01})
	for _, place := range places[1:] {
		symbols = append(symbols, joined(macho.Nlist64{Name: place, Type: 0x0f, Sect: 1})...)
	}
	return joined(
		macho.FileHeader{Magic: macho.Magic64, Cpu: macho.CpuArm64, Type: macho.TypeDylib, Ncmd: 1, Cmdsz: command}, uint32(0),
		macho.SymtabCmd{Cmd: macho.LoadCmdSymtab, Len: command, Symoff: header + command, Nsyms: uint32(len(places)),
			Stroff: uint32(header + command + len(symbols)), Strsize: uint32(len(table))},
		symbols, []byte(table))
}

// exportHeader is the export directory of a PE file.
type exportHeader struct {
	Flags, Time, Version, Name, Base         uint32
	Functions, Names                         uint32
	FunctionPlaces, NamePlaces, OrdinalPlace uint32
}

func windowsLibrary(functions []string) []byte {
	const start, address, file = 0x40, 0x1000, 0x400
	table, places := namesTable("", functions)
	pointers := address + uint32(binary.Size(exportHeader{}))
	text := pointers + 4*uint32(len(places))
	for i := range places {
		places[i] += text
	}
	content := joined(exportHeader{Names: uint32(len(places)), NamePlaces: pointers}, places, []byte(table))
	optional := pe.OptionalHeader64{Magic: 0x20b, NumberOfRvaAndSizes: 16}
	optional.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_EXPORT] = pe.DataDirectory{VirtualAddress: address, Size: uint32(len(content))}
	section := pe.SectionHeader32{Name: [8]uint8{'.', 'e', 'd', 'a', 't', 'a'}, VirtualSize: uint32(len(content)),
		VirtualAddress: address, SizeOfRawData: uint32(len(content)), PointerToRawData: file}
	raw := joined([]byte("MZ"+strings.Repeat("\x00", start-6)), uint32(start), []byte("PE\x00\x00"),
		pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, NumberOfSections: 1, SizeOfOptionalHeader: uint16(binary.Size(optional))},
		optional, section)
	return append(append(raw, make([]byte, file-len(raw))...), content...)
}
