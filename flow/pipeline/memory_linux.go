// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package pipeline

import (
	"os"
	"strconv"
	"strings"
)

// AvailableMemoryBytes returns the memory currently available without swapping
// in bytes, read from /proc/meminfo.
//
//	bytes, ok := pipeline.AvailableMemoryBytes()
func AvailableMemoryBytes() (int64, bool) {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	return parseMemInfo(raw)
}

func parseMemInfo(raw []byte) (int64, bool) {
	values := map[string]int64{}
	for line := range strings.Lines(string(raw)) {
		if key, kb, ok := parseMemInfoLine(line); ok {
			values[key] = kb
		}
	}
	if avail := values["MemAvailable"]; avail > 0 {
		return avail * 1024, true
	}
	if fallback := values["MemFree"] + values["Buffers"] + values["Cached"]; fallback > 0 {
		return fallback * 1024, true
	}
	return 0, false
}

func parseMemInfoLine(line string) (string, int64, bool) {
	key, rest, ok := strings.Cut(line, ":")
	if !ok {
		return "", 0, false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", 0, false
	}
	kb, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || kb <= 0 {
		return "", 0, false
	}
	return strings.TrimSpace(key), kb, true
}
