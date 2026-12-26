// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/programtest"
)

const ownManifest = `{"id":"com.oblikovati.flow","displayName":"Flow","version":"0.1.0","description":"Flow studies.","license":"GPL",
"sourceRepo":"https://github.com/Oblikovati/Oblikovati.AddIns.OpenFOAM","apiCompat":"0.172","iconSvg":"icon.svg"}`

// newReleaseOffice has a source at the API v0.172.0, for which no release of Flow exists.
func newReleaseOffice(t *testing.T) *office {
	t.Helper()
	o := newOffice(t)
	for name, content := range map[string]string{"manifest.json": ownManifest, "icon.svg": "<svg/>", "LICENSE": "GPL"} {
		if err := os.WriteFile(filepath.Join(o.tool.root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	revision := strings.Repeat("a1", 32)
	for start, output := range map[string]string{
		"go mod edit -json":                  `{"Require":[{"Path":"oblikovati.org/api","Version":"v0.172.0"}]}`,
		"git rev-parse --show-object-format": "sha256\n",
		"git rev-parse HEAD":                 revision + "\n",
		"git status":                         "",
		"gh release list":                    "[]",
		"gh api graphql":                     "",
		"git ls-tree":                        "",
		"gh api repos/Oblikovati/Oblikovati.AddIns.OpenFOAM/git/trees/":         `{"tree":[]}`,
		"gh api repos/Oblikovati/Oblikovati.API/releases/":                      `{"tag_name":"v0.172.0","published_at":"2026-12-25T17:50:39Z"}`,
		"gh api repos/Oblikovati/Oblikovati.AddIns.OpenFOAM/git/matching-refs/": "[]",
	} {
		o.fake.Answers[start] = programtest.Answer{Output: output}
	}
	return o
}

func TestReleaseRequestWritesTheOutputs(t *testing.T) {
	o := newReleaseOffice(t)
	outputs := filepath.Join(t.TempDir(), "outputs")
	if err := os.WriteFile(outputs, []byte("before=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := o.call("release", "request", "--github-output", outputs); code != 0 {
		t.Fatalf("got the code %d and %s", code, o.stderr.String())
	}
	raw, err := os.ReadFile(outputs)
	want := "before=1\nproceed=true\napi=v0.172.0\ntag=api-v0.172.0\nbump=false\n"
	if err != nil || string(raw) != want {
		t.Errorf("got the outputs %q, %v, want %q", raw, err, want)
	}
	if code := o.call("release", "branch", "--github-output", outputs, "v0.172.0"); code != 0 {
		t.Fatalf("got the code %d and %s", code, o.stderr.String())
	}
	if raw, _ := os.ReadFile(outputs); !strings.HasSuffix(string(raw), "\nrevision="+strings.Repeat("a1", 32)+"\n") {
		t.Errorf("got the outputs %q, want the revision", raw)
	}
}

func TestAStoppedRequestTellsTheReasonOnGitHub(t *testing.T) {
	o := newReleaseOffice(t)
	o.variables["GITHUB_ACTIONS"] = "true"
	o.fake.Answers["gh release list"] = programtest.Answer{Output: `[{"tagName":"api-v0.172.0"}]`}
	if code := o.call("release", "request"); code != 0 || !strings.Contains(o.stdout.String(), "::notice title=build release request::the release api-v0.172.0 exists") {
		t.Errorf("got the code %d and %q, want a notice with the reason", code, o.stdout.String())
	}
}

func TestTheRequestUsesTheVariablesOfTheRun(t *testing.T) {
	o := newReleaseOffice(t)
	o.variables["GITHUB_REF"] = "refs/heads/feat/x"
	if code := o.call("release", "request"); code != 1 || !strings.Contains(o.stderr.String(), "refs/heads/feat/x") {
		t.Errorf("got the code %d and %q, want one that names the branch", code, o.stderr.String())
	}
	o.variables = map[string]string{"GITHUB_REPOSITORY": "someone/fork"}
	if code := o.call("release", "request"); code != 1 || !strings.Contains(o.stderr.String(), "someone/fork") {
		t.Errorf("got the code %d and %q, want one that names the fork", code, o.stderr.String())
	}
	o.variables = map[string]string{"GITHUB_EVENT_NAME": "schedule", "GITHUB_SHA": "c0"}
	o.fake.Answers["gh api --paginate --method GET"] = programtest.Answer{Output: ""}
	if code := o.call("release", "request"); code != 0 || !strings.Contains(o.fake.Lines("gh api --paginate --method GET")[0], "head_sha=c0") {
		t.Errorf("got the code %d and %q, want a search for a failed run on this commit", code, o.stderr.String())
	}
}

func TestReleaseTasksNeedTheirArguments(t *testing.T) {
	o := newReleaseOffice(t)
	for _, arguments := range [][]string{{"release"}, {"release", "delete"}, {"release", "bump"}, {"release", "publish"}, {"release", "catalogue"}, {"release", "request", "v1"}, {"release", "sync", "x"}, {"package"}} {
		if code := o.call(arguments...); code != 2 {
			t.Errorf("%q: got the code %d, want 2", arguments, code)
		}
	}
	for part, arguments := range map[string][]string{
		"linux-386": {"package", "linux-386"}, "v0.172": {"release", "bump", "v0.172"}, "main": {"release", "preflight", "--revision", "main"},
		`"HEAD"`: {"release", "publish", "--revision", "HEAD", "dist"}, `"x"`: {"release", "sync", "--revision", "x"}, `"v1"`: {"release", "branch", "v1"},
	} {
		if code := o.call(arguments...); code != 1 || !strings.Contains(o.stderr.String(), part) {
			t.Errorf("%q: got the code %d and %q, want %s in it", arguments, code, o.stderr.String(), part)
		}
	}
}

func TestPreflightTellsWhatItAccepted(t *testing.T) {
	o := newReleaseOffice(t)
	if code := o.call("release", "preflight", "--revision", strings.Repeat("a1", 32), "--api", "v0.172.0"); code != 0 || !strings.Contains(o.stderr.String(), "api-v0.172.0") {
		t.Errorf("got the code %d and %q", code, o.stderr.String())
	}
	if code := o.call("release", "preflight", "--revision", strings.Repeat("a1", 32), "--api", "v0.173.0"); code != 1 || !strings.Contains(o.stderr.String(), "v0.173.0") {
		t.Errorf("got the code %d and %q, want a refusal of the different API", code, o.stderr.String())
	}
}

// The token comes only from the environment: an argument is visible to each program of the
// computer, and in the log.
func TestTheTokenOfTheCatalogueIsNeverShown(t *testing.T) {
	o := newReleaseOffice(t)
	o.variables["GITHUB_ACTIONS"] = "true"
	if code := o.call("release", "catalogue", t.TempDir()); code != 0 || !strings.Contains(o.stdout.String(), "::notice") || !strings.Contains(o.stdout.String(), "ADDINS_PUBLISH_TOKEN") {
		t.Errorf("got the code %d and %q, want success with a notice", code, o.stdout.String())
	}
	o.variables["ADDINS_PUBLISH_TOKEN"], o.variables["ADDINS_PUBLISH_URL"] = "very-secret-token", "http://localhost"
	if code := o.call("release", "catalogue", t.TempDir()); code != 1 || !strings.Contains(o.stderr.String(), "https://") {
		t.Errorf("got the code %d and %q, want the setting of the address", code, o.stderr.String())
	}
	if text := o.stderr.String() + o.stdout.String(); strings.Contains(text, "very-secret-token") {
		t.Errorf("got the token in %q", text)
	}
}

func TestRehearsalNeedsThePermissionForChangedFiles(t *testing.T) {
	o := newReleaseOffice(t)
	o.fake.Answers["git status"] = programtest.Answer{Output: " M main.go\n"}
	o.fake.Answers["go build"] = programtest.Answer{Err: errors.New("the build started")}
	o.fake.Answers["go mod download"] = programtest.Answer{Err: errors.New("the build started")}
	if code := o.call("release", "rehearse"); code != 1 || !strings.Contains(o.stderr.String(), "main.go") {
		t.Errorf("got the code %d and %q, want the changed file", code, o.stderr.String())
	}
	if code := o.call("release", "rehearse", "--allow-differences"); code != 1 || !strings.Contains(o.stderr.String(), "the build started") {
		t.Errorf("got the code %d and %q, want a build", code, o.stderr.String())
	}
}
