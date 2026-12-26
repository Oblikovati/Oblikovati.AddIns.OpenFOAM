// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package pipeline

import "testing"

func TestAvailableMemoryLinux(t *testing.T) {
	bytes, ok := AvailableMemoryBytes()
	if !ok || bytes <= 0 {
		t.Fatalf("AvailableMemoryBytes() = (%d, %v), want positive bytes on Linux", bytes, ok)
	}
	const sampleAvail = "MemTotal:       16384000 kB\nMemFree:         1000000 kB\nMemAvailable:    8192000 kB\nBuffers:          200000 kB\nCached:          3000000 kB\n"
	if got, ok := parseMemInfo([]byte(sampleAvail)); !ok || got != 8192000*1024 {
		t.Errorf("parseMemInfo(MemAvailable) = (%d, %v), want %d", got, ok, int64(8192000*1024))
	}
	const sampleFallback = "MemTotal:       16384000 kB\nMemFree:         1000000 kB\nBuffers:          200000 kB\nCached:          3000000 kB\n"
	if got, ok := parseMemInfo([]byte(sampleFallback)); !ok || got != 4200000*1024 {
		t.Errorf("parseMemInfo(fallback) = (%d, %v), want %d", got, ok, int64(4200000*1024))
	}
	if got, ok := parseMemInfo([]byte("SwapTotal: 1000 kB\n")); ok || got != 0 {
		t.Errorf("parseMemInfo(empty) = (%d, %v), want (0, false)", got, ok)
	}
}
