// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !linux && !windows && !darwin

package pipeline

// AvailableMemoryBytes reports that available memory is not known on this platform.
//
//	bytes, ok := pipeline.AvailableMemoryBytes()
func AvailableMemoryBytes() (int64, bool) {
	return 0, false
}
