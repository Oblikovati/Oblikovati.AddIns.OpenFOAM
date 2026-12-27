// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin

package pipeline

import (
	"os/exec"
	"strconv"
	"strings"
)

// AvailableMemoryBytes returns the free, inactive, and speculative memory
// reported by vm_stat in bytes.
//
//	bytes, ok := pipeline.AvailableMemoryBytes()
func AvailableMemoryBytes() (int64, bool) {
	out, err := exec.Command("vm_stat").Output()
	if err != nil {
		return 0, false
	}
	return parseVMStat(out)
}

func parseVMStat(raw []byte) (int64, bool) {
	var pageSize, pages int64
	for line := range strings.Lines(string(raw)) {
		if ps := parseVMStatPageSize(line); ps > 0 {
			pageSize = ps
			continue
		}
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if isAvailableVMStatKey(strings.TrimSpace(key)) {
			pages += parseVMStatPages(rest)
		}
	}
	if pageSize <= 0 || pages <= 0 {
		return 0, false
	}
	return pageSize * pages, true
}

func parseVMStatPageSize(line string) int64 {
	_, rest, ok := strings.Cut(line, "page size of ")
	if !ok {
		return 0
	}
	num, _, ok := strings.Cut(rest, " bytes")
	if !ok {
		return 0
	}
	size, err := strconv.ParseInt(strings.TrimSpace(num), 10, 64)
	if err != nil || size <= 0 {
		return 0
	}
	return size
}

func isAvailableVMStatKey(key string) bool {
	return key == "Pages free" || key == "Pages inactive" || key == "Pages speculative"
}

func parseVMStatPages(rest string) int64 {
	trimmed := strings.TrimSuffix(strings.TrimSpace(rest), ".")
	n, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
