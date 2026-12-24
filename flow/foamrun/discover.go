// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"cmp"
	"context"
	"crypto/rand"
	"path"
	"slices"
	"strconv"
	"strings"
)

var containerEngines = []string{"docker", "podman"}

var imageRepositories = []string{"opencfd/openfoam-run", "opencfd/openfoam-dev", "opencfd/openfoam-default"}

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

// imageRuntimes lists the local OpenFOAM images of each engine, newest first.
// Without the IDs of the user there is none: a container that runs as root
// writes case files that the user cannot change.
func imageRuntimes(ctx context.Context, probe SystemProbe) []Runtime {
	uid, uidKnown := userID(ctx, probe, "-u")
	gid, gidKnown := userID(ctx, probe, "-g")
	if !uidKnown || !gidKnown {
		return nil
	}
	var found []Runtime
	for _, engine := range containerEngines {
		for _, image := range localImages(ctx, probe, engine) {
			config := ContainerConfig{Engine: engine, Image: image, UID: uid, GID: gid}
			found = appendImage(ctx, probe, found, config)
		}
	}
	slices.SortStableFunc(found, func(a, b Runtime) int { return newestFirst(a.Version(), b.Version()) })
	return found
}

func userID(ctx context.Context, probe SystemProbe, option string) (int, bool) {
	if ctx.Err() != nil {
		return 0, false
	}
	out, err := probe.Output(ctx, "id", option)
	if err != nil {
		return 0, false
	}
	id, err := strconv.Atoi(strings.TrimSpace(string(out)))
	return id, err == nil
}

// localImages lists the OpenFOAM images that the engine has, in name order. An
// engine that is absent or fails has none.
func localImages(ctx context.Context, probe SystemProbe, engine string) []string {
	if ctx.Err() != nil {
		return nil
	}
	out, err := probe.Output(ctx, engine, "image", "ls", "--format", "{{.Repository}}:{{.Tag}}")
	if err != nil {
		return nil
	}
	var images []string
	for _, image := range strings.Fields(string(out)) {
		repository, tag, _ := strings.Cut(image, ":")
		// Podman puts the registry in front of the repository.
		if slices.Contains(imageRepositories, strings.TrimPrefix(repository, "docker.io/")) && tag != "<none>" {
			images = append(images, image)
		}
	}
	slices.Sort(images)
	return images
}

// appendImage reads the version and the launcher from inside the image, because
// a tag such as "latest" proves no version. An image with several versions gives
// the newest.
func appendImage(ctx context.Context, probe SystemProbe, found []Runtime, c ContainerConfig) []Runtime {
	folders, ok := insideImage(ctx, probe, c, "ls", "-1", packageRoot)
	if !ok {
		return found
	}
	var usable []Runtime
	for _, name := range strings.Fields(folders) {
		if !strings.HasPrefix(name, packagePrefix) {
			continue
		}
		if config, ok := inspectImageFolder(ctx, probe, c, path.Join(packageRoot, name)); ok {
			usable = append(usable, NewContainer(config))
		}
	}
	slices.SortStableFunc(usable, func(a, b Runtime) int { return newestFirst(a.Version(), b.Version()) })
	return append(found, usable[:min(1, len(usable))]...)
}

func inspectImageFolder(ctx context.Context, probe SystemProbe, c ContainerConfig, folder string) (ContainerConfig, bool) {
	raw, ok := insideImage(ctx, probe, c, "cat", path.Join(folder, apiInfoPath))
	if !ok {
		return c, false
	}
	version, err := ParseAPIInfo([]byte(raw))
	if err != nil {
		return c, false
	}
	c.Version, c.Launcher = version, path.Join(folder, launcherPath)
	_, ok = insideImage(ctx, probe, c, "ls", c.Launcher)
	return c, ok
}

// insideImage runs one simple program in the image, without network and without
// a pull. The container has a name, because a cancel ends only its client.
func insideImage(ctx context.Context, probe SystemProbe, c ContainerConfig, program string, args ...string) (string, bool) {
	if ctx.Err() != nil {
		return "", false
	}
	name := "flow-probe-" + rand.Text()
	argv := []string{c.Engine, "run", "--rm", "--pull=never", "--name", name, "--network", "none", "--entrypoint", program, c.Image}
	out, err := probe.Output(ctx, append(argv, args...)...)
	if err != nil && ctx.Err() != nil {
		removeProbeContainer(ctx, probe, c.Engine, name)
	}
	return string(out), err == nil
}

// removeProbeContainer has its own time limit, because ctx is cancelled. An error
// has no receiver, and it has little effect: a container that runs ends and goes
// by itself after its simple program. A container that the engine makes only after
// this command never starts, but it stays in the list of the engine. Its random
// name blocks no other run.
func removeProbeContainer(ctx context.Context, probe SystemProbe, engine, name string) {
	limited, stop := context.WithTimeout(context.WithoutCancel(ctx), containerLimit)
	defer stop()
	_, _ = probe.Output(limited, removeArguments(engine, name)...)
}
