// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

// fakeSystem is a computer with fixed variables, files, and command results.
type fakeSystem struct {
	env, files, outputs map[string]string
	globs               map[string][]string
	calls               [][]string
	reads               []string
	recording           sync.Mutex
	// during is called while a command with this program runs, for example a cancel.
	duringProgram string
	during        func()
}

func newFakeSystem() *fakeSystem {
	return &fakeSystem{env: map[string]string{}, files: map[string]string{}, outputs: map[string]string{},
		globs: map[string][]string{}}
}

func (s *fakeSystem) Env(name string) string       { return s.env[name] }
func (s *fakeSystem) Glob(pattern string) []string { return s.globs[pattern] }

func (s *fakeSystem) ReadFile(file string) ([]byte, error) {
	s.reads = append(s.reads, file)
	text, found := s.files[file]
	if !found {
		return nil, errors.New("no such file")
	}
	return []byte(text), nil
}

func (s *fakeSystem) Output(ctx context.Context, argv ...string) ([]byte, error) {
	s.record(argv)
	if s.during != nil && slices.Contains(argv, s.duringProgram) {
		s.during()
	}
	text, found := s.outputs[strings.Join(withoutName(argv), " ")]
	if !found || ctx.Err() != nil {
		return nil, errors.New("command failed")
	}
	return []byte(text), nil
}

func (s *fakeSystem) record(argv []string) {
	s.recording.Lock()
	defer s.recording.Unlock()
	s.calls = append(s.calls, argv)
}

// containerRuns gives the starts of a container.
func (s *fakeSystem) containerRuns() [][]string {
	return slices.DeleteFunc(slices.Clone(s.calls), func(argv []string) bool { return !slices.Contains(argv, "run") })
}

// containerName gives the value of --name, or "" without one.
func containerName(argv []string) string {
	i := slices.Index(argv, "--name")
	if i < 0 {
		return ""
	}
	return argv[i+1]
}

// withoutName removes the name of the container, which is different each time.
func withoutName(argv []string) []string {
	i := slices.Index(argv, "--name")
	if i < 0 {
		return argv
	}
	return slices.Concat(argv[:i], argv[i+2:])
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

// image adds an installation to an image. An image can have more than one.
func (s *fakeSystem) image(engine, image string, api int) {
	root := fmt.Sprintf("/usr/lib/openfoam/openfoam%d", api)
	s.imageText(engine, image, fmt.Sprintf("%s/META-INFO/api-info\napi=%d\npatch=0\n\n%s/etc/openfoam\n", root, api, root))
}

// imageText adds a text to the answer of the search in an image.
func (s *fakeSystem) imageText(engine, image, text string) {
	s.outputs[engine+" run --rm --pull=never --network none --entrypoint find "+image+
		" -L /usr/lib/openfoam -mindepth 3 -maxdepth 3"+
		" ( -path /usr/lib/openfoam/openfoam*/etc/openfoam -print ) -o"+
		" ( -path /usr/lib/openfoam/openfoam*/META-INFO/api-info -print -exec cat {} ; -printf \\n )"] += text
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

func TestDiscoverInspectsAFolderOnce(t *testing.T) {
	system := newFakeSystem()
	system.install("/usr/lib/openfoam/openfoam2612", 2612)
	system.env["WM_PROJECT_DIR"] = "/opt/broken/"
	system.globs["/usr/lib/openfoam/openfoam*"] = []string{"/usr/lib/openfoam/openfoam2612", "/opt/broken"}
	got := labels(foamrun.Discover(context.Background(), system, "/opt/broken"))
	if !slices.Equal(got, []string{"native 2612 /usr/lib/openfoam/openfoam2612"}) {
		t.Fatalf("got %q", got)
	}
	want := []string{"/opt/broken/META-INFO/api-info", "/usr/lib/openfoam/openfoam2612/META-INFO/api-info",
		"/usr/lib/openfoam/openfoam2612/etc/openfoam"}
	if !slices.Equal(system.reads, want) {
		t.Fatalf("read %q\nwant %q", system.reads, want)
	}
}

func TestDiscoverUsesTheNewestFolderOfAnImage(t *testing.T) {
	system := newFakeSystem()
	system.user()
	const image = "opencfd/openfoam-run:latest"
	system.images("docker", image)
	for _, api := range []int{2512, 2612, 2606} {
		system.image("docker", image, api)
	}
	got := labels(foamrun.Discover(context.Background(), system, ""))
	if !slices.Equal(got, []string{"docker 2612 " + image}) {
		t.Fatalf("got %q, want only the newest", got)
	}
}

// A start of a container takes about a second, and a computer can have many images.
func TestDiscoverStartsOneContainerForEachImage(t *testing.T) {
	system := fullSystem()
	foamrun.Discover(context.Background(), system, "")
	if runs := system.containerRuns(); len(runs) != 3 {
		t.Fatalf("got %d containers for 3 images: %q", len(runs), runs)
	}
}

func TestDiscoverExaminesTheImagesTogether(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := fullSystem()
		system.duringProgram, system.during = "run", func() { time.Sleep(time.Second) }
		begin := time.Now()
		found := foamrun.Discover(context.Background(), system, "")
		if waited := time.Since(begin); waited != time.Second || len(found) != 6 {
			t.Fatalf("got %d runtimes after %v, want 6 after 1s", len(found), waited)
		}
	})
}

// Each incomplete installation is refused, and it does not hide a good one.
func TestDiscoverSkipsAnIncompleteFolderOfAnImage(t *testing.T) {
	const folder = "/usr/lib/openfoam/openfoam2612"
	for name, text := range map[string]string{
		"no launcher":     folder + "/META-INFO/api-info\napi=2612\npatch=0\n\n",
		"no version":      folder + "/etc/openfoam\n",
		"a wrong version": folder + "/META-INFO/api-info\napi=x\n\n" + folder + "/etc/openfoam\n",
		"other text":      "find: no permission\n",
	} {
		system := newFakeSystem()
		system.user()
		system.images("docker", "opencfd/openfoam-run:x")
		system.imageText("docker", "opencfd/openfoam-run:x", text)
		system.image("docker", "opencfd/openfoam-run:x", 2606)
		got := labels(foamrun.Discover(context.Background(), system, ""))
		if !slices.Equal(got, []string{"docker 2606 opencfd/openfoam-run:x"}) {
			t.Errorf("%s: got %q, want only 2606", name, got)
		}
	}
}

func TestPanicOfASearchReachesTheCaller(t *testing.T) {
	system := fullSystem()
	system.duringProgram, system.during = "run", func() { panic("search") }
	defer func() {
		if recover() == nil {
			t.Error("got no panic in the goroutine of the caller")
		}
	}()
	foamrun.Discover(context.Background(), system, "")
}

func TestProbeContainersHaveDifferentNames(t *testing.T) {
	system := fullSystem()
	foamrun.Discover(context.Background(), system, "")
	var names []string
	for _, call := range system.containerRuns() {
		name := containerName(call)
		if !strings.HasPrefix(name, "flow-probe-") || slices.Contains(names, name) {
			t.Errorf("got the name %q in %q, want a new name flow-probe-...", name, call)
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		t.Fatal("no container ran")
	}
}

func TestDiscoverEndsTheProbeContainerOnACancel(t *testing.T) {
	system := newFakeSystem()
	system.user()
	system.images("podman", "opencfd/openfoam-run:2606")
	system.image("podman", "opencfd/openfoam-run:2606", 2606)
	ctx, cancel := context.WithCancel(context.Background())
	system.duringProgram, system.during = "find", cancel
	if found := foamrun.Discover(ctx, system, ""); len(found) != 0 {
		t.Fatalf("got %q after the cancel", labels(found))
	}
	last := system.calls[len(system.calls)-1]
	name := containerName(system.calls[len(system.calls)-2])
	if !slices.Equal(last, []string{"podman", "rm", "-f", name}) {
		t.Fatalf("got the last command %q, want the removal of the container %q", last, name)
	}
}
