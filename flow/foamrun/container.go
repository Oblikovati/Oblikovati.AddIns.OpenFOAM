// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// ContainerConfig describes one local image. Engine is the bare name docker or podman,
// which the system finds in PATH. Launcher is the path of the OpenFOAM launcher inside
// the image, and UID and GID are those of the user.
type ContainerConfig struct {
	Engine, Image, Launcher string
	UID, GID                int
	Version                 Version
}

// CaseMount is the folder of the case inside the container.
const CaseMount = "/work"

type containerRuntime struct{ config ContainerConfig }

// NewContainer runs programs in a new container of a local image, as the user
// and without network. It downloads no image. Docker and Podman have the same argument form.
//
// Limits: the case folder is mounted without an SELinux relabel option (:z, :Z),
// because a relabel changes the files of the computer. With SELinux in enforcing
// mode the container can get no access to the case folder. A rootless Docker
// daemon maps --user to a subordinate user, so it is not supported.
//
// Example: rt := foamrun.NewContainer(foamrun.ContainerConfig{Engine: "docker", Image: image,
// Launcher: launcher, UID: 1000, GID: 1000, Version: foamrun.Version{API: 2612}})
func NewContainer(c ContainerConfig) Runtime {
	return containerRuntime{config: c}
}

func (c containerRuntime) Label() string {
	return fmt.Sprintf("%s %d %s", c.config.Engine, c.config.Version.API, c.config.Image)
}

func (c containerRuntime) Version() Version { return c.config.Version }

func (c containerRuntime) Process(r Request) (ProcessSpec, error) {
	line, err := programLine(r)
	if err != nil {
		return ProcessSpec{}, err
	}
	if err := c.checkNames(r); err != nil {
		return ProcessSpec{}, err
	}
	// The random part makes sure that a stop or a removal by name never ends the
	// container of another run, also when two runs have the same RunName.
	name := r.RunName + "-" + rand.Text()
	return ProcessSpec{
		Argv:       append(c.runArguments(name, r.CaseDir), line...),
		Dir:        r.CaseDir,
		StopArgv:   []string{c.config.Engine, "stop", "-t", "10", name},
		KillArgv:   []string{c.config.Engine, "kill", name},
		RemoveArgv: removeArguments(c.config.Engine, name),
		Engine:     c.config.Engine,
		Container:  name,
	}, nil
}

// checkNames refuses an engine that EndLeftover would refuse: the lock file of a run
// keeps the engine, and after a crash the next start could not end the container.
func (c containerRuntime) checkNames(r Request) error {
	if !slices.Contains(containerEngines, c.config.Engine) {
		return fmt.Errorf("container engine %q: expected one of %s, without a path", c.config.Engine, strings.Join(containerEngines, ", "))
	}
	if r.RunName == "" {
		return errors.New(`run name "": expected a name for the container, to stop it`)
	}
	return nil
}

// removeArguments ends and removes a container in each state. Unlike a kill, it
// also removes a container that its client made but did not start.
func removeArguments(engine, name string) []string {
	return []string{engine, "rm", "-f", name}
}

// runArguments is the command up to and including the image. The option --init is
// necessary, because a solver that is process 1 ignores the end signal.
func (c containerRuntime) runArguments(name, caseDir string) []string {
	user := strconv.Itoa(c.config.UID) + ":" + strconv.Itoa(c.config.GID)
	argv := []string{c.config.Engine, "run", "--rm", "--pull=never", "--init", "--name", name, "--user", user}
	// Rootless Podman maps the user to another ID inside the container, which
	// cannot write the mounted case folder. keep-id keeps the ID.
	if c.config.Engine == "podman" && c.config.UID != 0 {
		argv = append(argv, "--userns=keep-id")
	}
	return append(argv, "--network", "none", "-e", "HOME="+CaseMount, "-v", caseDir+":"+CaseMount,
		"-w", CaseMount, "--entrypoint", c.config.Launcher, c.config.Image)
}
