// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"oblikovati.org/flow/tools/build/addin"
)

// releasesQuery reads the manifest of the commit of each release. One question is sufficient for
// 100 releases, and nobody can change the answer without a change of a tag.
const releasesQuery = `query($owner:String!,$name:String!,$endCursor:String){repository(owner:$owner,name:$name){` +
	`releases(first:100,after:$endCursor){nodes{tagName isDraft tagCommit{file(path:"manifest.json"){object{... on Blob{text}}}}}` +
	` pageInfo{hasNextPage endCursor}}}}`

const releasesAnswer = `.data.repository.releases.nodes[]|{tag:.tagName,draft:.isDraft,manifest:.tagCommit.file.object.text}`

// flowRelease is a release of Flow with the version in its manifest.
type flowRelease struct {
	tag     string
	version flowVersion
}

// permits tells if a new release can have a version after this one, the newest.
func (r flowRelease) permits(version flowVersion) bool {
	return r.tag == "" || r.version.olderThan(version)
}

// newestRelease gives the release with the highest version, or none with an empty tag. It is not
// always that of the newest API: a person can release for an older API later.
func (p Pipeline) newestRelease(ctx context.Context, repository string) (flowRelease, error) {
	owner, name, _ := strings.Cut(repository, "/")
	text, err := p.output(ctx, "gh", "api", "graphql", "--paginate", "-f", "owner="+owner, "-f", "name="+name, "-f", "query="+releasesQuery, "--jq", releasesAnswer)
	if tags := withoutManifest(text); err != nil && len(tags) > 0 {
		return flowRelease{}, unreadable(repository, tags, err)
	}
	if err != nil {
		return flowRelease{}, err
	}
	return highestOf(json.NewDecoder(strings.NewReader(text)), repository)
}

// withoutManifest reads the answer that gh gives together with its error: GitHub refuses the
// question when one commit does not have the file. With an error of a different type, no
// release is at fault.
func withoutManifest(text string) (tags []string) {
	var answer refusedAnswer
	// The pages before the fault have a different form, and they leave the answer empty.
	for lines := json.NewDecoder(strings.NewReader(text)); lines.Decode(&answer) == nil; {
	}
	for _, fault := range answer.Errors {
		if fault.Type != "NOT_FOUND" {
			return nil
		}
	}
	for _, node := range answer.Data.Repository.Releases.Nodes {
		if node.TagCommit != nil && node.TagCommit.File == nil {
			tags = append(tags, node.TagName)
		}
	}
	return tags
}

// refusedAnswer is what GitHub gives when it has an error for a part of the question.
type refusedAnswer struct {
	Data struct {
		Repository struct{ Releases struct{ Nodes []releaseNode } }
	}
	Errors []struct{ Type string }
}

// releaseNode is a release as GitHub gives it. A draft can have no commit.
type releaseNode struct {
	TagName   string
	TagCommit *struct{ File *struct{} }
}

// unreadable names releases that this pipeline cannot have made, because it proves the manifest
// before each release.
func unreadable(repository string, tags []string, cause error) error {
	return fmt.Errorf("the releases %q have no readable %s at their tag, expected one with the version of Flow. "+
		"Look at each of them. If Flow does not need it, delete it with \"gh release delete <tag> --repo %s\", then start again: %w",
		tags, addin.ManifestFile, repository, cause)
}

func highestOf(lines *json.Decoder, repository string) (newest flowRelease, err error) {
	for {
		found, err := nextRelease(lines, repository)
		if errors.Is(err, io.EOF) {
			return newest, nil
		}
		if err != nil {
			return flowRelease{}, err
		}
		if newest.permits(found.version) {
			newest = found
		}
	}
}

// nextRelease skips a draft, because it has no tag and thus no manifest.
func nextRelease(lines *json.Decoder, repository string) (flowRelease, error) {
	var line struct {
		Tag, Manifest string
		Draft         bool
	}
	for line.Draft = true; line.Draft; {
		line.Draft = false
		if err := lines.Decode(&line); err != nil {
			return flowRelease{}, err
		}
	}
	version, err := versionIn(line.Manifest)
	if err != nil {
		return flowRelease{}, unreadable(repository, []string{line.Tag}, err)
	}
	return flowRelease{line.Tag, version}, nil
}

func versionIn(text string) (flowVersion, error) {
	var m manifest
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return flowVersion{}, err
	}
	return parseFlowVersion(m.Version)
}

// versionFault refuses a version that is not higher than that of each release. A bundle with
// the same version would replace the one of the older desktops in the catalogue.
func (p Pipeline) versionFault(ctx context.Context, source Source) error {
	version, err := parseFlowVersion(source.manifest.Version)
	if err != nil {
		return nil //nolint:nilerr // the fault of the manifest has this error already
	}
	newest, err := p.newestRelease(ctx, source.Repository)
	if err == nil && !newest.permits(version) {
		err = fmt.Errorf("%s: version is %s, but the release %s has %s, expected a higher version", addin.ManifestFile, version, newest.tag, newest.version)
	}
	return err
}
