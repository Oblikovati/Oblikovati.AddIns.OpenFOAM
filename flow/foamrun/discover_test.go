// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
)

// fakeSystem is a computer with fixed variables, files, and command results.
type fakeSystem struct {
	env, files, outputs map[string]string
	globs               map[string][]string
	calls               [][]string
}

func newFakeSystem() *fakeSystem {
	return &fakeSystem{env: map[string]string{}, files: map[string]string{}, outputs: map[string]string{},
		globs: map[string][]string{}}
}

func (s *fakeSystem) Env(name string) string       { return s.env[name] }
func (s *fakeSystem) Glob(pattern string) []string { return s.globs[pattern] }

func (s *fakeSystem) ReadFile(file string) ([]byte, error) {
	text, found := s.files[file]
	if !found {
		return nil, errors.New("no such file")
	}
	return []byte(text), nil
}

func (s *fakeSystem) Output(ctx context.Context, argv ...string) ([]byte, error) {
	s.calls = append(s.calls, argv)
	text, found := s.outputs[strings.Join(argv, " ")]
	if !found || ctx.Err() != nil {
		return nil, errors.New("command failed")
	}
	return []byte(text), nil
}

func (s *fakeSystem) install(folder string, api int) {
	s.files[path.Join(folder, "META-INFO/api-info")] = fmt.Sprintf("api=%d\npatch=0\n", api)
	s.files[path.Join(folder, "etc/openfoam")] = "#!/bin/bash\n"
}

func (s *fakeSystem) user() {
	s.outputs["id -u"], s.outputs["id -g"] = "1000\n", "1001\n"
}

func (s *fakeSystem) images(engine string, names ...string) {
	s.outputs[engine+" image ls --format {{.Repository}}:{{.Tag}}"] = strings.Join(names, "\n") + "\n"
}

func (s *fakeSystem) image(engine, image string, api int) {
	root := fmt.Sprintf("/usr/lib/openfoam/openfoam%d", api)
	run := func(program string) string {
		return engine + " run --rm --pull=never --network none --entrypoint " + program + " " + image + " "
	}
	s.outputs[run("ls")+"-1 /usr/lib/openfoam"] = path.Base(root) + "\n"
	s.outputs[run("cat")+root+"/META-INFO/api-info"] = fmt.Sprintf("api=%d\npatch=0\n", api)
	s.outputs[run("ls")+root+"/etc/openfoam"] = root + "/etc/openfoam\n"
}

func labels(runtimes []foamrun.Runtime) []string {
	var found []string
	for _, runtime := range runtimes {
		found = append(found, runtime.Label())
	}
	return found
}

func fullSystem() *fakeSystem {
	s := newFakeSystem()
	s.user()
	s.env["WM_PROJECT_DIR"] = "/home/ana/OpenFOAM-v2606"
	s.install("/srv/chosen", 2512)
	s.install("/home/ana/OpenFOAM-v2606", 2606)
	s.install("/usr/lib/openfoam/openfoam2512", 2512)
	s.install("/usr/lib/openfoam/openfoam2612", 2612)
	s.globs["/usr/lib/openfoam/openfoam*"] = []string{
		"/usr/lib/openfoam/openfoam2512", "/usr/lib/openfoam/openfoam2612"}
	s.images("docker", "ubuntu:24.04", "opencfd/openfoam-default:latest", "opencfd/openfoam-run:<none>",
		"opencfd/openfoam-dev:2612")
	s.images("podman", "docker.io/opencfd/openfoam-run:2606")
	s.image("docker", "opencfd/openfoam-default:latest", 2512)
	s.image("docker", "opencfd/openfoam-dev:2612", 2612)
	s.image("podman", "docker.io/opencfd/openfoam-run:2606", 2606)
	return s
}

func TestDiscoverOrder(t *testing.T) {
	system := fullSystem()
	got := labels(foamrun.Discover(context.Background(), system, "/srv/chosen"))
	want := []string{
		"native 2512 /srv/chosen",
		"native 2606 /home/ana/OpenFOAM-v2606",
		"native 2612 /usr/lib/openfoam/openfoam2612",
		"native 2512 /usr/lib/openfoam/openfoam2512",
		"docker 2612 opencfd/openfoam-dev:2612",
		"podman 2606 docker.io/opencfd/openfoam-run:2606",
		"docker 2512 opencfd/openfoam-default:latest",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	for _, call := range system.calls {
		if slices.Contains(call, "pull") {
			t.Errorf("discovery pulled an image: %q", call)
		}
	}
}

func TestDiscoveredContainerRunsAsTheUser(t *testing.T) {
	system := newFakeSystem()
	system.user()
	system.images("docker", "opencfd/openfoam-default:latest")
	system.image("docker", "opencfd/openfoam-default:latest", 2512)
	found := foamrun.Discover(context.Background(), system, "")
	if len(found) != 1 {
		t.Fatalf("got %q", labels(found))
	}
	spec, err := found[0].Process(checkMeshRequest())
	if err != nil || !slices.Contains(spec.Argv, "1000:1001") ||
		!slices.Contains(spec.Argv, "/usr/lib/openfoam/openfoam2512/etc/openfoam") {
		t.Fatalf("got %q, %v", spec.Argv, err)
	}
}

func TestDiscoverListsAFolderOnce(t *testing.T) {
	system := newFakeSystem()
	system.install("/usr/lib/openfoam/openfoam2612", 2612)
	system.env["WM_PROJECT_DIR"] = "/usr/lib/openfoam/openfoam2612/"
	system.globs["/usr/lib/openfoam/openfoam*"] = []string{"/usr/lib/openfoam/openfoam2612"}
	got := labels(foamrun.Discover(context.Background(), system, "/usr/lib/openfoam/openfoam2612"))
	if !slices.Equal(got, []string{"native 2612 /usr/lib/openfoam/openfoam2612"}) {
		t.Fatalf("got %q", got)
	}
}

func TestDiscoverNamesFoundationBuild(t *testing.T) {
	system := newFakeSystem()
	system.files["/opt/openfoam12/etc/openfoam"] = "#!/bin/bash\n"
	if found := foamrun.Discover(context.Background(), system, "/opt/openfoam12"); len(found) != 0 {
		t.Fatalf("got %q, want no runtime", labels(found))
	}
	err := foamrun.Explain("/opt/openfoam12", system)
	if err == nil || !strings.Contains(err.Error(), "openfoam.org") {
		t.Fatalf("got %v, want an error that names openfoam.org", err)
	}
}

func TestDiscoverSkipsAnImageThatFails(t *testing.T) {
	system := newFakeSystem()
	system.user()
	system.images("docker", "opencfd/openfoam-dev:broken", "opencfd/openfoam-run:2606")
	system.image("docker", "opencfd/openfoam-run:2606", 2606)
	got := labels(foamrun.Discover(context.Background(), system, ""))
	if !slices.Equal(got, []string{"docker 2606 opencfd/openfoam-run:2606"}) {
		t.Fatalf("got %q", got)
	}
}

func TestDiscoverWithoutUserIDsHasNoContainer(t *testing.T) {
	system := newFakeSystem()
	system.images("docker", "opencfd/openfoam-run:2606")
	system.image("docker", "opencfd/openfoam-run:2606", 2606)
	if found := foamrun.Discover(context.Background(), system, ""); len(found) != 0 {
		t.Fatalf("got %q, want none: a container as root makes files of root", labels(found))
	}
}

func TestDiscoverObeysACancelledContext(t *testing.T) {
	system := fullSystem()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	foamrun.Discover(ctx, system, "")
	if len(system.calls) != 0 {
		t.Fatalf("commands after the cancel: %q", system.calls)
	}
}
