// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix && !linux

package foamrun_test

import "syscall"

func processExists(id int) bool { return syscall.Kill(id, 0) == nil }
