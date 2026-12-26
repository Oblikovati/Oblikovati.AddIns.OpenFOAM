// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import "testing"

func TestCasePathFormOfEachSystem(t *testing.T) {
	for _, c := range []struct {
		folder  string
		windows bool
		ok      bool
	}{
		{`C:\Users\ana\flow_1`, true, true},
		{"d:/cases/s1", true, true},
		{`C:\Users\Ana Maria`, true, false},
		{`C:relative`, true, false},
		{`C:\a:b`, true, false},
		{`\\server\share\s1`, true, false},
		{`1:\cases`, true, false},
		{"/cases/s1", true, false},
		{"/cases/s1", false, true},
		{`/cases\s1`, false, false},
		{`C:\cases`, false, false},
		{"", false, false},
		{"", true, false},
	} {
		if err := checkCasePath(c.folder, c.windows); (err == nil) != c.ok {
			t.Errorf("path %q, Windows %t: got %v, want permitted %t", c.folder, c.windows, err, c.ok)
		}
	}
}
