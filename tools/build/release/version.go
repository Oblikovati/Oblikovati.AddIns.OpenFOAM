// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
)

// APIVersion is a stable version of oblikovati.org/api.
type APIVersion struct{ Major, Minor, Patch int }

var versionForm = regexp.MustCompile(`^v(0|[1-9]\d{0,8})\.(0|[1-9]\d{0,8})\.(0|[1-9]\d{0,8})$`)

// ParseAPIVersion reads "v0.172.0". A pre-release, a branch, or a short form is an error,
// because a release of Flow must name exactly one stable release of the API.
//
//	api, err := release.ParseAPIVersion("v0.172.0")
func ParseAPIVersion(text string) (APIVersion, error) {
	fields := versionForm.FindStringSubmatch(text)
	if fields == nil {
		return APIVersion{}, fmt.Errorf("API version %q: expected a stable release in the form vMAJOR.MINOR.PATCH", text)
	}
	var numbers [3]int
	for i := range numbers {
		numbers[i], _ = strconv.Atoi(fields[i+1]) // the form permits only numbers of 9 digits
	}
	return APIVersion{numbers[0], numbers[1], numbers[2]}, nil
}

// String is the version as the go tool writes it: "v0.172.0".
//
//	requirement := "oblikovati.org/api@" + api.String()
func (v APIVersion) String() string { return fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch) }

// Compat is the value of apiCompat in the manifest: "0.172".
//
//	same := manifest.APICompat == api.Compat()
func (v APIVersion) Compat() string { return fmt.Sprintf("%d.%d", v.Major, v.Minor) }

// Tag is the tag of the release of Flow for this API: "api-v0.172.0".
//
//	commit, err := p.commitOf(ctx, repository, "tags/"+api.Tag())
func (v APIVersion) Tag() string { return "api-" + v.String() }

// Branch is the branch with the bump to this API: "automation/api-v0.172.0".
//
//	commit, err := p.commitOf(ctx, repository, "heads/"+api.Branch())
func (v APIVersion) Branch() string { return "automation/api-" + v.String() }

// OlderThan compares the numbers, because v0.9 is older than v0.10.
//
//	if api.OlderThan(required) { return errors.New("no step back") }
func (v APIVersion) OlderThan(other APIVersion) bool {
	return cmp.Or(cmp.Compare(v.Major, other.Major), cmp.Compare(v.Minor, other.Minor), cmp.Compare(v.Patch, other.Patch)) < 0
}

// flowVersion is the version of Flow in the manifest. The catalogue has one entry for each
// version, so each release needs its own.
type flowVersion APIVersion

func parseFlowVersion(text string) (flowVersion, error) {
	numbers, err := ParseAPIVersion("v" + text)
	if err != nil {
		return flowVersion{}, fmt.Errorf("version %q of Flow: expected the form MAJOR.MINOR.PATCH", text)
	}
	return flowVersion(numbers), nil
}

// String is the version as the manifest has it: "0.1.0".
func (v flowVersion) String() string { return APIVersion(v).String()[1:] }

func (v flowVersion) olderThan(other flowVersion) bool {
	return APIVersion(v).OlderThan(APIVersion(other))
}

func (v flowVersion) next() flowVersion { return flowVersion{v.Major, v.Minor, v.Patch + 1} }
