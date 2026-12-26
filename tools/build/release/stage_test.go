// SPDX-License-Identifier: GPL-3.0-or-later

package release_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/addin"
	"oblikovati.org/flow/tools/build/librarytest"
	"oblikovati.org/flow/tools/build/platform"
	"oblikovati.org/flow/tools/build/program"
	"oblikovati.org/flow/tools/build/programtest"
	"oblikovati.org/flow/tools/build/release"
)

const (
	own      = "Oblikovati/Oblikovati.AddIns.OpenFOAM"
	apiPath  = "gh api repos/Oblikovati/Oblikovati.API/releases/"
	ownPath  = "gh api repos/" + own
	tagsPath = ownPath + "/git/matching-refs/tags/"
	headPath = ownPath + "/git/matching-refs/heads/"
	runsPath = "gh api --paginate --method GET repos/" + own + "/actions/workflows/release.yml/runs"
	manifest = `{
  "id": "com.oblikovati.flow",
  "displayName": "Flow",
  "version": "0.1.0",
  "description": "Flow studies.",
  "license": "GPL-3.0-or-later",
  "sourceRepo": "https://github.com/` + own + `",
  "apiCompat": "0.172",
  "iconSvg": "icon.svg"
}
`
)

// revision is a commit ID of a repository with the object format SHA-256, as this one.
var revision = strings.Repeat("a1", 32)

// stage is a source folder at the API v0.172.0 with a fake go, git, and gh. Nothing is
// published yet for this API.
type stage struct {
	pipeline release.Pipeline
	fake     *programtest.FakeRunner
	required string // the API version in go.mod
	replaced string // the module of a replace line in go.mod
	tag      string // the commit of the release tag, or ""
}

func newStage(t *testing.T) *stage {
	t.Helper()
	s := &stage{required: "v0.172.0"}
	s.fake = &programtest.FakeRunner{Answers: map[string]programtest.Answer{}}
	s.pipeline = release.Pipeline{Root: t.TempDir(), Runner: s.fake}
	for name, content := range map[string]string{"manifest.json": manifest, "icon.svg": "<svg/>", "LICENSE": "GPL", "go.sum": "old"} {
		s.write(t, name, content)
	}
	s.answer("git rev-parse HEAD", revision+"\n")
	s.answer("git rev-parse --show-object-format", "sha256\n")
	s.answer("git status --porcelain", "")
	s.apiRelease("latest", "v0.172.0", "")
	s.apiRelease("tags/v0.172.0", "v0.172.0", "")
	s.answer("gh release list", "[]")
	s.answer("gh api graphql", "")
	s.workflows("aa")
	s.answer("git ls-tree", "100644 blob aa\t.github/workflows/ci.yml\n")
	s.answer("go mod download", "")
	s.answer("go list -m", s.folderWith(t, "Apache"))
	s.answer("go env GOROOT", s.folderWith(t, "BSD"))
	s.answer(headPath, "[]")
	s.answer(runsPath, "")
	s.fake.Answers["go mod edit -json"] = programtest.Answer{Work: s.showModule}
	s.fake.Answers[tagsPath] = programtest.Answer{Work: s.showTag}
	return s
}

// showModule and showTag give the state of the moment, which a command of the test can change.
func (s *stage) showModule(program.Command) (string, error) {
	replace := ""
	if s.replaced != "" {
		replace = fmt.Sprintf(`,"Replace":[{"Old":{"Path":%q},"New":{"Path":"../x"}}]`, s.replaced)
	}
	return fmt.Sprintf(`{"Module":{"Path":"oblikovati.org/flow"},"Require":[{"Path":"oblikovati.org/api","Version":%q}]%s}`, s.required, replace), nil
}

func (s *stage) showTag(program.Command) (string, error) {
	if s.tag == "" {
		return "[]", nil
	}
	return fmt.Sprintf(`[{"ref":"refs/tags/api-v0.172.0","object":{"sha":%q}}]`, s.tag), nil
}

// statuses answers each "git status" with the next text.
func (s *stage) statuses(texts ...string) {
	s.fake.Answers["git status --porcelain"] = programtest.Answer{Work: func(program.Command) (string, error) {
		status := texts[0]
		texts = texts[1:]
		return status, nil
	}}
}

func (s *stage) answer(start, output string) {
	s.fake.Answers[start] = programtest.Answer{Output: output}
}

func (s *stage) fail(start, reason string) {
	s.fake.Answers[start] = programtest.Answer{Err: errors.New(reason)}
}

// apiRelease answers for a release of the API. more is, for example, `,"draft":true`.
func (s *stage) apiRelease(which, tag, more string) {
	s.answer(apiPath+which, fmt.Sprintf(`{"tag_name":%q,"published_at":"2026-12-25T17:50:39Z"%s}`, tag, more))
}

func (s *stage) write(t *testing.T, name, content string) {
	t.Helper()
	path := filepath.Join(s.pipeline.Root, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func (s *stage) read(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(s.pipeline.Root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// packages fills a folder with the packages of the platforms, as the jobs of a release do.
func (s *stage) packages(t *testing.T, platforms ...platform.Platform) string {
	t.Helper()
	builder := addin.Builder{Root: s.pipeline.Root, Runner: s.fake}
	dist := filepath.Join(t.TempDir(), "dist")
	for _, p := range platforms {
		s.fake.Answers["go build"] = programtest.Answer{Work: func(command program.Command) (string, error) {
			return "", programtest.WriteOutput(command, librarytest.Of(p.System, addin.ABI()...))
		}}
		if err := builder.Package(context.Background(), p, dist); err != nil {
			t.Fatal(err)
		}
	}
	return dist
}

// folderWith is a folder of the go tool with a license text and the header of the ABI.
func (s *stage) folderWith(t *testing.T, license string) string {
	t.Helper()
	folder := t.TempDir()
	err := errors.Join(os.Mkdir(filepath.Join(folder, "include"), 0o700),
		os.WriteFile(filepath.Join(folder, "include", "oblikovati_addin.h"), []byte("/* the ABI */"), 0o600),
		os.WriteFile(filepath.Join(folder, "LICENSE"), []byte(license), 0o600))
	if err != nil {
		t.Fatal(err)
	}
	return folder
}

// workflows sets the ID of ci.yml on main.
func (s *stage) workflows(id string) {
	s.answer(ownPath+"/git/trees/main", `{"truncated":false,"tree":[{"path":"README.md","type":"blob","sha":"ee"},{"path":".github/workflows","type":"tree","sha":"ff"},
{"path":".github/workflows/ci.yml","type":"blob","sha":"`+id+`"}]}`)
}

// released sets the releases of Flow with their versions: "api-v0.171.0 0.1.0".
func (s *stage) released(releases ...string) {
	var lines []string
	for _, release := range releases {
		tag, version, _ := strings.Cut(release, " ")
		lines = append(lines, fmt.Sprintf(`{"tag":%q,"draft":false,"manifest":%q}`, tag, `{"version":"`+version+`"}`))
	}
	s.answer("gh api graphql", strings.Join(lines, "\n"))
}

// expectError fails without an error that has each of the parts.
func expectError(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("got no error, want one with %q", parts)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("got the error %q, want %q in it", err, part)
		}
	}
}

// changes gives the commands that change something on GitHub.
func (s *stage) changes() []string {
	var lines []string
	for _, start := range []string{"git push", "git -c", "gh release create", "gh api --method P", "gh api --method D"} {
		lines = append(lines, s.fake.Lines(start)...)
	}
	return lines
}
