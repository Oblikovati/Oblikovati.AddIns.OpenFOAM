// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"cmp"
	"context"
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
	var found []Runtime
	var seen []string
	for _, folder := range []string{setting, probe.Env("WM_PROJECT_DIR")} {
		found, seen = addNative(found, seen, folder, probe)
	}
	for _, runtime := range packageRuntimes(probe) {
		found, seen = addNative(found, seen, runtime.root, probe)
	}
	return append(found, imageRuntimes(ctx, probe)...)
}

// addNative appends the installation in folder if it is usable and not seen.
func addNative(found []Runtime, seen []string, folder string, probe SystemProbe) ([]Runtime, []string) {
	if folder == "" || slices.Contains(seen, path.Clean(folder)) {
		return found, seen
	}
	folder = path.Clean(folder)
	version, err := inspectFolder(folder, probe)
	if err != nil {
		return found, seen
	}
	return append(found, NewNative(folder, version)), append(seen, folder)
}

// packageRuntimes lists the installations of the Linux packages, newest first.
func packageRuntimes(probe SystemProbe) []nativeRuntime {
	var found []nativeRuntime
	for _, folder := range probe.Glob(path.Join(packageRoot, packagePrefix+"*")) {
		version, err := inspectFolder(folder, probe)
		if err == nil {
			found = append(found, nativeRuntime{root: folder, version: version})
		}
	}
	slices.SortFunc(found, func(a, b nativeRuntime) int {
		return cmp.Or(newestFirst(a.version, b.version), strings.Compare(a.root, b.root))
	})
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
// a tag such as "latest" proves no version.
func appendImage(ctx context.Context, probe SystemProbe, found []Runtime, c ContainerConfig) []Runtime {
	folders, ok := insideImage(ctx, probe, c, "ls", "-1", packageRoot)
	if !ok {
		return found
	}
	for _, name := range strings.Fields(folders) {
		if config, usable := inspectImageFolder(ctx, probe, c, path.Join(packageRoot, name)); usable {
			return append(found, NewContainer(config))
		}
	}
	return found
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
// a pull.
func insideImage(ctx context.Context, probe SystemProbe, c ContainerConfig, program string, args ...string) (string, bool) {
	if ctx.Err() != nil {
		return "", false
	}
	argv := []string{c.Engine, "run", "--rm", "--pull=never", "--network", "none", "--entrypoint", program, c.Image}
	out, err := probe.Output(ctx, append(argv, args...)...)
	return string(out), err == nil
}
