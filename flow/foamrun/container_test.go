// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
)

const launcher2606 = "/usr/lib/openfoam/openfoam2606/etc/openfoam"

func newTestContainer(engine string, uid int) foamrun.Runtime {
	return foamrun.NewContainer(foamrun.ContainerConfig{
		Engine: engine, Image: "opencfd/openfoam-run:2606", Launcher: launcher2606,
		UID: uid, GID: uid, Version: foamrun.Version{API: 2606}})
}

func checkMeshRequest() foamrun.Request {
	return foamrun.Request{RunName: "flow-s1-solve", CaseDir: "/cases/s1", Program: "checkMesh", Ranks: 1}
}

func TestContainerRunsAsTheUserWithoutNetwork(t *testing.T) {
	got, err := newTestContainer("docker", 1000).Process(checkMeshRequest())
	if err != nil {
		t.Fatal(err)
	}
	name := containerName(got.Argv)
	if !strings.HasPrefix(name, "flow-s1-solve-") {
		t.Fatalf("container name %q, want the run name and a random part", name)
	}
	want := []string{"docker", "run", "--rm", "--pull=never", "--init", "--name", name, "--user", "1000:1000", "--network", "none",
		"-e", "HOME=/work", "-v", "/cases/s1:/work", "-w", "/work", "--entrypoint", launcher2606,
		"opencfd/openfoam-run:2606", "checkMesh"}
	if !slices.Equal(got.Argv, want) {
		t.Fatalf("got  %q\nwant %q", got.Argv, want)
	}
	if !slices.Equal(got.StopArgv, []string{"docker", "stop", "-t", "10", name}) {
		t.Fatalf("stop command %q", got.StopArgv)
	}
	if !slices.Equal(got.KillArgv, []string{"docker", "kill", name}) {
		t.Fatalf("kill command %q", got.KillArgv)
	}
	if !slices.Equal(got.RemoveArgv, []string{"docker", "rm", "-f", name}) {
		t.Fatalf("remove command %q", got.RemoveArgv)
	}
	if got.Engine != "docker" || got.Container != name {
		t.Fatalf("engine %q and container %q, want docker and %q", got.Engine, got.Container, name)
	}
}

func TestOnlyRootlessPodmanKeepsTheUserID(t *testing.T) {
	for _, c := range []struct {
		engine string
		uid    int
		keep   bool
	}{{"podman", 1000, true}, {"podman", 0, false}, {"docker", 1000, false}} {
		got, err := newTestContainer(c.engine, c.uid).Process(checkMeshRequest())
		if err != nil || slices.Contains(got.Argv, "--userns=keep-id") != c.keep {
			t.Errorf("%s uid %d: got %q, %v", c.engine, c.uid, got.Argv, err)
		}
	}
}

func TestContainerParallelCommand(t *testing.T) {
	request := checkMeshRequest()
	request.Program, request.Ranks = "simpleFoam", 4
	got, err := newTestContainer("docker", 1000).Process(request)
	want := []string{"opencfd/openfoam-run:2606", "mpirun", "-np", "4", "simpleFoam", "-parallel"}
	if err != nil || !slices.Equal(got.Argv[len(got.Argv)-len(want):], want) {
		t.Fatalf("got %q, %v", got.Argv, err)
	}
}

// EndLeftover accepts only the name of an engine. A run with a different one would thus
// leave a container that the next start cannot end.
func TestContainerRunsOnlyAnEngineThatCanEndALeftover(t *testing.T) {
	for _, engine := range []string{"/usr/bin/docker", "./podman", "nerdctl", ""} {
		_, err := newTestContainer(engine, 1000).Process(checkMeshRequest())
		if err == nil || !strings.Contains(err.Error(), "docker, podman") {
			t.Errorf("engine %q: got the error %v, want one that names the engines", engine, err)
		}
	}
}

func TestContainerNeedsARunName(t *testing.T) {
	request := checkMeshRequest()
	request.RunName = ""
	_, err := newTestContainer("docker", 1000).Process(request)
	if err == nil || !strings.Contains(err.Error(), "run name") {
		t.Fatalf("got %v, want an error about the run name", err)
	}
}

func TestContainerLabel(t *testing.T) {
	c := newTestContainer("docker", 1000)
	if c.Label() != "docker 2606 opencfd/openfoam-run:2606" || c.Version().API != 2606 {
		t.Fatalf("got label %q, version %+v", c.Label(), c.Version())
	}
}
