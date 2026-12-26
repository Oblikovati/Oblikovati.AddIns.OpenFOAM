// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"oblikovati.org/flow/tools/build/platform"
	"oblikovati.org/flow/tools/build/release"
)

// uploadLimit is for one bundle of less than 10 MB.
const uploadLimit = 5 * time.Minute

func (b buildTool) pipeline() release.Pipeline {
	return release.Pipeline{Root: b.root, Runner: b.runner, Repository: b.variable("GITHUB_REPOSITORY")}
}

func (b buildTool) packageOne(ctx context.Context, arguments []string) error {
	flags := flagsOf("package")
	if err := parse(flags, arguments, "<platform>"); err != nil {
		return err
	}
	target, err := platform.Named(flags.Arg(0))
	if err != nil {
		return err
	}
	return b.builder().Package(ctx, target, "dist")
}

func (b buildTool) releaseRequest(ctx context.Context, arguments []string) error {
	flags := flagsOf("release request")
	reference := flags.String("api-ref", "", "")
	outputs := flags.String("github-output", "", "")
	if err := parse(flags, arguments); err != nil {
		return err
	}
	request, err := b.pipeline().Request(ctx, release.RequestOptions{APIRef: *reference, Event: b.variable("GITHUB_EVENT_NAME"),
		Commit: b.variable("GITHUB_SHA"), Ref: b.variable("GITHUB_REF")})
	if err != nil {
		return err
	}
	if request.Reason != "" {
		b.notice(flags.Name(), request.Reason)
	}
	return b.giveOutputs(*outputs, request.Outputs())
}

// giveOutputs appends to the file of GitHub Actions, and shows the values to a person.
func (b buildTool) giveOutputs(path, text string) error {
	b.say(b.stderr, text)
	if path == "" {
		return nil
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = file.WriteString(text)
	return errors.Join(err, file.Close())
}

func (b buildTool) notice(task, text string) {
	b.say(b.stderr, fmt.Sprintf("build %s: %s\n", task, text))
	b.annotate("notice", task, text)
}

func (b buildTool) releaseBump(ctx context.Context, arguments []string) error {
	flags := flagsOf("release bump")
	if err := parse(flags, arguments, "<vX.Y.Z>"); err != nil {
		return err
	}
	api, err := release.ParseAPIVersion(flags.Arg(0))
	if err != nil {
		return err
	}
	return b.pipeline().Bump(ctx, api)
}

func (b buildTool) releaseBranch(ctx context.Context, arguments []string) error {
	flags := flagsOf("release branch")
	outputs := flags.String("github-output", "", "")
	if err := parse(flags, arguments, "<vX.Y.Z>"); err != nil {
		return err
	}
	api, err := release.ParseAPIVersion(flags.Arg(0))
	if err != nil {
		return err
	}
	revision, err := b.pipeline().Branch(ctx, api)
	if err != nil {
		return err
	}
	return b.giveOutputs(*outputs, "revision="+revision+"\n")
}

func (b buildTool) releasePreflight(ctx context.Context, arguments []string) error {
	flags := flagsOf("release preflight")
	revision := flags.String("revision", "", "")
	api := flags.String("api", "", "")
	if err := parse(flags, arguments); err != nil {
		return err
	}
	source, err := b.pipeline().Preflight(ctx, release.Check{Revision: *revision, API: *api})
	if err == nil {
		b.say(b.stderr, fmt.Sprintf("the commit %s can become the release %s\n", source.Revision, source.API.Tag()))
	}
	return err
}

func (b buildTool) releasePublish(ctx context.Context, arguments []string) error {
	flags := flagsOf("release publish")
	revision := flags.String("revision", "", "")
	if err := parse(flags, arguments, "<dist>"); err != nil {
		return err
	}
	address, err := b.pipeline().Publish(ctx, *revision, flags.Arg(0))
	if address != "" {
		b.notice(flags.Name(), "the release is at "+address)
	}
	return err
}

func (b buildTool) releaseSync(ctx context.Context, arguments []string) error {
	flags := flagsOf("release sync")
	revision := flags.String("revision", "", "")
	if err := parse(flags, arguments); err != nil {
		return err
	}
	text, err := b.pipeline().Sync(ctx, *revision)
	if text != "" {
		b.notice(flags.Name(), text)
	}
	return err
}

func (b buildTool) releaseCatalogue(ctx context.Context, arguments []string) error {
	flags := flagsOf("release catalogue")
	if err := parse(flags, arguments, "<dist>"); err != nil {
		return err
	}
	to := release.Catalogue{URL: cmp.Or(b.variable("ADDINS_PUBLISH_URL"), release.DefaultCatalogue),
		Token: b.variable("ADDINS_PUBLISH_TOKEN"), Client: http.DefaultClient, Limit: uploadLimit}
	text, err := b.pipeline().Catalogue(ctx, to, flags.Arg(0))
	if text != "" {
		b.notice(flags.Name(), text)
	}
	return err
}

func (b buildTool) releaseRehearse(ctx context.Context, arguments []string) error {
	flags := flagsOf("release rehearse")
	differences := flags.Bool("allow-differences", false, "")
	if err := parse(flags, arguments); err != nil {
		return err
	}
	text, err := b.pipeline().Rehearse(ctx, release.RehearsalOptions{Platforms: platform.BuiltOn(b.system, b.chip), AllowDifferences: *differences})
	if err == nil {
		b.say(b.stdout, text)
	}
	return err
}
