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

// newestRelease gives the release with the highest version, or none with an empty tag. It is not
// always that of the newest API: a person can release for an older API later.
func (p Pipeline) newestRelease(ctx context.Context, repository string) (flowRelease, error) {
	owner, name, _ := strings.Cut(repository, "/")
	text, err := p.output(ctx, "gh", "api", "graphql", "--paginate", "-f", "owner="+owner, "-f", "name="+name, "-f", "query="+releasesQuery, "--jq", releasesAnswer)
	if err != nil {
		return flowRelease{}, err
	}
	newest, err := highestOf(json.NewDecoder(strings.NewReader(text)))
	if err != nil {
		return flowRelease{}, fmt.Errorf("releases of %s: %w", repository, err)
	}
	return newest, nil
}

func highestOf(lines *json.Decoder) (newest flowRelease, err error) {
	for {
		found, err := nextRelease(lines)
		if errors.Is(err, io.EOF) {
			return newest, nil
		}
		if err != nil {
			return flowRelease{}, err
		}
		if newest.tag == "" || newest.version.olderThan(found.version) {
			newest = found
		}
	}
}

// nextRelease skips a draft, because it has no tag and thus no manifest.
func nextRelease(lines *json.Decoder) (flowRelease, error) {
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
	var m manifest
	if err := json.Unmarshal([]byte(line.Manifest), &m); err != nil {
		return flowRelease{}, fmt.Errorf("%s of %s: %w", addin.ManifestFile, line.Tag, err)
	}
	version, err := parseFlowVersion(m.Version)
	return flowRelease{line.Tag, version}, err
}

// versionFault refuses a version that is not higher than that of each release. A bundle with
// the same version would replace the one of the older desktops in the catalogue.
func (p Pipeline) versionFault(ctx context.Context, source Source) error {
	version, err := parseFlowVersion(source.manifest.Version)
	if err != nil {
		return nil //nolint:nilerr // the fault of the manifest has this error already
	}
	newest, err := p.newestRelease(ctx, source.Repository)
	if err == nil && newest.tag != "" && !newest.version.olderThan(version) {
		err = fmt.Errorf("%s: version is %s, but the release %s has %s, expected a higher version", addin.ManifestFile, version, newest.tag, newest.version)
	}
	return err
}
