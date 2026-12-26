// SPDX-License-Identifier: GPL-3.0-or-later

// Package release has the steps from a release of oblikovati.org/api to a release of Flow. It
// reaches GitHub only through the program gh, and the catalogue through HTTPS (ADR-0017).
package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"oblikovati.org/flow/tools/build/addin"
	"oblikovati.org/flow/tools/build/program"
)

// Pipeline does the steps of a release in a source folder.
//
//	p := release.Pipeline{Root: ".", Runner: program.System{Shown: os.Stderr}}
type Pipeline struct {
	Root   string
	Runner program.Runner
	// Repository is the one in which a workflow runs, "owner/name". Empty on a computer.
	Repository string
}

// manifest has the fields that the catalogue and the host need.
type manifest struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Version     string `json:"version"`
	Description string `json:"description"`
	License     string `json:"license"`
	SourceRepo  string `json:"sourceRepo"`
	APICompat   string `json:"apiCompat"`
	IconSVG     string `json:"iconSvg"`
}

func (p Pipeline) path(name string) string { return filepath.Join(p.Root, name) }

func (p Pipeline) manifest() (manifest, error) {
	var m manifest
	raw, err := os.ReadFile(p.path(addin.ManifestFile))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("%s: %w", addin.ManifestFile, err)
	}
	return m, nil
}

// fault names each field that the catalogue would refuse.
func (m manifest) fault() error {
	var faults []error
	for _, field := range [][2]string{{"id", m.ID}, {"displayName", m.DisplayName},
		{"description", m.Description}, {"license", m.License}, {"sourceRepo", m.SourceRepo}} {
		if strings.TrimSpace(field[1]) == "" {
			faults = append(faults, fmt.Errorf("%s: the field %q is %q, expected a text", addin.ManifestFile, field[0], field[1]))
		}
	}
	if _, err := parseFlowVersion(m.Version); err != nil {
		faults = append(faults, fmt.Errorf("%s: %w", addin.ManifestFile, err))
	}
	if m.IconSVG != addin.IconFile {
		faults = append(faults, fmt.Errorf("%s: iconSvg is %q, expected %q", addin.ManifestFile, m.IconSVG, addin.IconFile))
	}
	return errors.Join(faults...)
}

var repositoryForm = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// repository is the one of the manifest. A release in a different one, such as a fork, would
// name a wrong source for a program with the GPL.
func (p Pipeline) repository() (string, error) {
	m, err := p.manifest()
	if err != nil {
		return "", err
	}
	name, onGitHub := strings.CutPrefix(m.SourceRepo, "https://github.com/")
	if !onGitHub || !repositoryForm.MatchString(name) {
		return "", fmt.Errorf("%s: sourceRepo is %q, expected https://github.com/<owner>/<name>", addin.ManifestFile, m.SourceRepo)
	}
	if p.Repository != "" && p.Repository != name {
		return "", fmt.Errorf("this is the repository %q, expected %q, the sourceRepo of %s", p.Repository, name, addin.ManifestFile)
	}
	return name, nil
}

// goModule is the part of the answer of "go mod edit -json" that a release needs.
type goModule struct {
	Require []struct{ Path, Version string }
	Replace []struct{ Old struct{ Path string } }
}

// requirement is what go.mod tells about the API.
type requirement struct {
	api      APIVersion
	replaced []string // the modules that a replace line exchanges
}

func (p Pipeline) requirement(ctx context.Context) (requirement, error) {
	raw, err := p.goTool(ctx, "mod", "edit", "-json")
	if err != nil {
		return requirement{}, err
	}
	var module goModule
	if err := json.Unmarshal([]byte(raw), &module); err != nil {
		return requirement{}, fmt.Errorf("go.mod as JSON: %w", err)
	}
	return module.requirement()
}

func (m goModule) requirement() (requirement, error) {
	var found requirement
	for _, line := range m.Replace {
		found.replaced = append(found.replaced, line.Old.Path)
	}
	for _, line := range m.Require {
		if line.Path == addin.APIModule {
			api, err := ParseAPIVersion(line.Version)
			found.api = api
			return found, err
		}
	}
	return found, fmt.Errorf("go.mod requires %+v, expected %s", m.Require, addin.APIModule)
}

func (p Pipeline) output(ctx context.Context, argv ...string) (string, error) {
	text, err := p.Runner.Output(ctx, program.Command{Folder: p.Root, Argv: argv})
	return strings.TrimRight(text, "\r\n"), err
}

func (p Pipeline) goTool(ctx context.Context, arguments ...string) (string, error) {
	return p.Runner.Output(ctx, program.Command{Folder: p.Root, Environment: addin.GoVariables(), Argv: append([]string{"go"}, arguments...)})
}

func (p Pipeline) head(ctx context.Context) (string, error) {
	return p.output(ctx, "git", "rev-parse", "HEAD")
}

// changedFiles are the lines of "git status": each file that is not in the commit.
func (p Pipeline) changedFiles(ctx context.Context) ([]string, error) {
	text, err := p.output(ctx, "git", "status", "--porcelain")
	if err != nil || text == "" {
		return nil, err
	}
	return strings.Split(text, "\n"), nil
}

// revisionDigits is the length of a commit ID for each object format of git. This repository
// has SHA-256, and most others have SHA-1.
var revisionDigits = map[string]int{"sha1": 40, "sha256": 64}

// checkRevision accepts only a full commit ID in the format of this repository. A name or a
// short ID can mean a different commit later.
func (p Pipeline) checkRevision(ctx context.Context, revision string) error {
	format, err := p.output(ctx, "git", "rev-parse", "--show-object-format")
	if err != nil {
		return err
	}
	digits, known := revisionDigits[format]
	if !known {
		return fmt.Errorf("the object format of this repository is %q, expected sha1 or sha256", format)
	}
	if len(revision) != digits || strings.Trim(revision, "0123456789abcdef") != "" {
		return fmt.Errorf("revision %q: expected the full commit ID, %d digits of 0-9 and a-f", revision, digits)
	}
	return nil
}
