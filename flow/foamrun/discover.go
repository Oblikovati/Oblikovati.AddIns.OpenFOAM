// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"
)

// Discover returns each usable installation, also outside the version window:
// the folder of setting, then WM_PROJECT_DIR, then the package folders, then
// the local images. It pulls no image. A candidate that fails is not in the
// list; Explain says why for a folder.
//
// Example: found := foamrun.Discover(ctx, probe, "/opt/OpenFOAM-v2612")
func Discover(ctx context.Context, probe SystemProbe, setting string) []Runtime {
	search := folderSearch{probe: probe}
	chosen := search.usable(setting, probe.Env("WM_PROJECT_DIR"))
	packaged := search.usable(probe.Glob(path.Join(packageRoot, packagePrefix+"*"))...)
	slices.SortFunc(packaged, func(a, b Runtime) int {
		return cmp.Or(newestFirst(a.Version(), b.Version()), strings.Compare(a.Label(), b.Label()))
	})
	return slices.Concat(chosen, packaged, imageRuntimes(ctx, probe))
}

// folderSearch inspects each folder one time only, also a folder that is not
// usable.
type folderSearch struct {
	probe     SystemProbe
	inspected []string
}

// usable gives the installations in the folders that were not inspected before.
func (s *folderSearch) usable(folders ...string) []Runtime {
	var found []Runtime
	for _, folder := range folders {
		folder = path.Clean(folder) // "" becomes ".", which is not absolute
		if slices.Contains(s.inspected, folder) {
			continue
		}
		s.inspected = append(s.inspected, folder)
		if version, err := inspectFolder(folder, s.probe); err == nil {
			found = append(found, NewNative(folder, version))
		}
	}
	return found
}

func newestFirst(a, b Version) int {
	return cmp.Or(cmp.Compare(b.API, a.API), cmp.Compare(b.Patch, a.Patch))
}
