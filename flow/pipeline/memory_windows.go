// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package pipeline

import (
	"syscall"
	"unsafe"
)

var globalMemoryStatusEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// memoryStatusEx matches the Windows MEMORYSTATUSEX structure.
type memoryStatusEx struct {
	length               uint32
	memoryLoad           uint32
	totalPhys            uint64
	availPhys            uint64
	totalPageFile        uint64
	availPageFile        uint64
	totalVirtual         uint64
	availVirtual         uint64
	availExtendedVirtual uint64
}

// AvailableMemoryBytes returns the available physical memory in bytes via
// GlobalMemoryStatusEx.
//
//	bytes, ok := pipeline.AvailableMemoryBytes()
func AvailableMemoryBytes() (int64, bool) {
	var status memoryStatusEx
	status.length = uint32(unsafe.Sizeof(status))
	ok, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if ok == 0 || status.availPhys == 0 {
		return 0, false
	}
	return int64(status.availPhys), true
}
