// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"context"
	"crypto/rand"
	"path"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/guard"
)

var containerEngines = []string{"docker", "podman"}

var imageRepositories = []string{"opencfd/openfoam-run", "opencfd/openfoam-dev", "opencfd/openfoam-default"}

// imageRuntimes lists the local OpenFOAM images of each engine, newest first.
// Without the IDs of the user there is none: a container that runs as root
// writes case files that the user cannot change.
func imageRuntimes(ctx context.Context, probe SystemProbe) []Runtime {
	uid, uidKnown := userID(ctx, probe, "-u")
	gid, gidKnown := userID(ctx, probe, "-g")
	if !uidKnown || !gidKnown {
		return nil
	}
	var images []ContainerConfig
	for _, engine := range containerEngines {
		for _, image := range localImages(ctx, probe, engine) {
			images = append(images, ContainerConfig{Engine: engine, Image: image, UID: uid, GID: gid})
		}
	}
	found := examineTogether(ctx, probe, images)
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

// examineTogether reads the images at the same time, because each start of a container takes
// about a second. The result has the order of the images.
func examineTogether(ctx context.Context, probe SystemProbe, images []ContainerConfig) []Runtime {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	newest := make([][]Runtime, len(images))
	examineEach(images, stop, func(i int) { newest[i] = newestInImage(ctx, probe, images[i]) })
	return slices.Concat(newest...)
}

// examineEach returns after the end of all searches, also after a panic of one.
func examineEach(images []ContainerConfig, stop func(), examine func(i int)) {
	for i := range images {
		defer guard.Relay(stop, func() { examine(i) })()
	}
}

// newestInImage reads the versions and the launchers from inside the image, because a tag
// such as "latest" proves no version. An image with several versions gives the newest, and an
// image that fails gives none.
func newestInImage(ctx context.Context, probe SystemProbe, c ContainerConfig) []Runtime {
	listing, ok := insideImage(ctx, probe, c, "find", imageSearch...)
	if !ok {
		return nil
	}
	var usable []Runtime
	for _, config := range installationsIn(listing, c) {
		usable = append(usable, NewContainer(config))
	}
	slices.SortStableFunc(usable, func(a, b Runtime) int { return newestFirst(a.Version(), b.Version()) })
	return usable[:min(1, len(usable))]
}

// imageSearch finds the installations of an image with one program, and thus with one
// container. It gives the path of each launcher, and the path and the text of each api-info.
var imageSearch = []string{"-L", packageRoot, "-mindepth", "3", "-maxdepth", "3",
	"(", "-path", path.Join(packageRoot, packagePrefix+"*", launcherPath), "-print", ")", "-o",
	"(", "-path", path.Join(packageRoot, packagePrefix+"*", apiInfoPath), "-print",
	"-exec", "cat", "{}", ";", "-printf", `\n`, ")"}

// installationsIn reads the output of imageSearch. An installation has a launcher and a version.
func installationsIn(listing string, c ContainerConfig) []ContainerConfig {
	launchers, folders, infos := readListing(listing)
	var found []ContainerConfig
	for _, folder := range folders {
		version, err := ParseAPIInfo([]byte(infos[folder]))
		if err == nil && launchers[folder] {
			c.Version, c.Launcher = version, path.Join(folder, launcherPath)
			found = append(found, c)
		}
	}
	return found
}

// readListing gives the folders with a launcher, and the folders with an api-info in the order
// of the listing with its text.
func readListing(listing string) (launchers map[string]bool, folders []string, infos map[string]string) {
	launchers, infos = map[string]bool{}, map[string]string{}
	folder := ""
	for line := range strings.Lines(listing) {
		file := strings.TrimSpace(line)
		if root, isLauncher := strings.CutSuffix(file, "/"+launcherPath); isLauncher {
			launchers[root] = true
			continue
		}
		if root, isInfo := strings.CutSuffix(file, "/"+apiInfoPath); isInfo {
			folder, folders = root, append(folders, root)
			continue
		}
		infos[folder] += line
	}
	return launchers, folders, infos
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
