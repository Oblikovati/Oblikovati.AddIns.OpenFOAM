// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"io/fs"
	"runtime"
	"testing"
	"testing/fstest"
)

func TestDefaultRanks(t *testing.T) {
	cases := []struct{ cores, cells, want int }{
		{16, 23124, 2}, {16, 1_000_000, 14}, {2, 1_000_000, 1}, {16, 100, 1},
		{1, 0, 1}, {0, -5, 1}, {16, 139_999, 13},
	}
	for _, c := range cases {
		if got := DefaultRanks(c.cores, c.cells); got != c.want {
			t.Errorf("DefaultRanks(%d, %d) = %d, want %d", c.cores, c.cells, got, c.want)
		}
	}
}

// fakeCPUTree is /sys/devices/system/cpu with one sibling list for each logical CPU.
func fakeCPUTree(siblings map[string]string) fs.FS {
	tree := fstest.MapFS{"cpufreq/policy0/scaling_governor": {Data: []byte("powersave\n")}}
	for cpu, list := range siblings {
		tree[cpu+"/topology/thread_siblings_list"] = &fstest.MapFile{Data: []byte(list + "\n")}
	}
	return tree
}

func TestCountCoresCountsEachSiblingSetOnce(t *testing.T) {
	cases := []struct {
		name     string
		siblings map[string]string
		want     int
	}{
		{"two threads for each core", map[string]string{"cpu0": "0,2", "cpu1": "1,3", "cpu2": "0,2", "cpu3": "1,3"}, 2},
		{"one thread for each core", map[string]string{"cpu0": "0", "cpu1": "1", "cpu10": "10"}, 3},
		{"no topology", nil, 0},
	}
	for _, c := range cases {
		if got := countCores(fakeCPUTree(c.siblings)); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestUsableCores(t *testing.T) {
	cases := []struct{ found, logical, want int }{
		{16, 32, 16}, {0, 8, 8}, {16, 4, 4},
	}
	for _, c := range cases {
		if got := usableCores(c.found, c.logical); got != c.want {
			t.Errorf("usableCores(%d, %d) = %d, want %d", c.found, c.logical, got, c.want)
		}
	}
}

func TestPhysicalCoresIsWithinTheLogicalCPUs(t *testing.T) {
	if got := PhysicalCores(); got < 1 || got > runtime.NumCPU() {
		t.Fatalf("got %d, want 1 to %d", got, runtime.NumCPU())
	}
}
