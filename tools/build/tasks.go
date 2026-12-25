// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"oblikovati.org/flow/tools/build/addin"
	"oblikovati.org/flow/tools/build/platform"
	"oblikovati.org/flow/tools/build/quality"
)

// task is one entry of the command line.
type task struct {
	call string // the arguments, for the usage
	does string
	work func(b buildTool, ctx context.Context, arguments []string) error
}

var tasks = map[string]task{
	"matrix":  {"[--platform all|linux|darwin|windows]", "print the matrix of the platforms for GitHub Actions", buildTool.matrix},
	"native":  {"", "run the unit tests and build the library on this computer, without make", buildTool.native},
	"header":  {"", "copy the C header of the add-in ABI from the API module to include/", buildTool.header},
	"library": {"", "build the library for this computer into build/ and check its exports", buildTool.library},
	"dup":     {"", "fail when 3 % or more of the Go lines are duplicated (needs npx)", buildTool.duplication},
	"package": {"<platform>", "build a platform into dist/: the bundle, the library, and the manifest", buildTool.packageOne},

	"release request":   {"[--api-ref vX.Y.Z] [--github-output <file>]", "tell if a release for the latest API is necessary; only reads", buildTool.releaseRequest},
	"release bump":      {"<vX.Y.Z>", "set the API version in go.mod, go.sum, and manifest.json, and the next version of Flow", buildTool.releaseBump},
	"release branch":    {"[--github-output <file>] <vX.Y.Z>", "give the commit for a release; pushes a branch with the bump when go.mod is older", buildTool.releaseBranch},
	"release preflight": {"[--api vX.Y.Z] --revision <commit>", "check a commit before a release; only reads", buildTool.releasePreflight},
	"release publish":   {"--revision <commit> <dist>", "make the release on GitHub from the packages of all platforms", buildTool.releasePublish},
	"release sync":      {"--revision <commit>", "move main forward to the released commit, never with force", buildTool.releaseSync},
	"release catalogue": {"<dist>", "send the bundles to the add-in catalogue; needs ADDINS_PUBLISH_TOKEN", buildTool.releaseCatalogue},
	"release rehearse":  {"[--allow-differences]", "do a release on this computer and send nothing", buildTool.releaseRehearse},
}

func usage() string {
	var text strings.Builder
	text.WriteString("usage: go run ./tools/build <task>\n")
	for _, name := range slices.Sorted(maps.Keys(tasks)) {
		_, _ = fmt.Fprintf(&text, "  %s\n      %s\n", strings.TrimSpace(name+" "+tasks[name].call), tasks[name].does)
	}
	return text.String()
}

// parse reads the flags of a task and refuses other arguments than the expected ones.
func parse(flags *flag.FlagSet, arguments []string, expected ...string) error {
	flags.SetOutput(io.Discard)
	if err := flags.Parse(arguments); err != nil {
		return fmt.Errorf("%w: %s: %w", errUsage, flags.Name(), err)
	}
	if flags.NArg() != len(expected) {
		return fmt.Errorf("%w: %s got the arguments %q after its flags, expected %q", errUsage, flags.Name(), flags.Args(), expected)
	}
	return nil
}

func flagsOf(name string) *flag.FlagSet { return flag.NewFlagSet(name, flag.ContinueOnError) }

func (b buildTool) builder() addin.Builder { return addin.Builder{Root: b.root, Runner: b.runner} }

func (b buildTool) here() (platform.Platform, error) { return platform.Named(b.system + "-" + b.chip) }

func (b buildTool) matrix(_ context.Context, arguments []string) error {
	flags := flagsOf("matrix")
	system := flags.String("platform", "all", "")
	if err := parse(flags, arguments); err != nil {
		return err
	}
	platforms, err := platform.Selected(*system)
	if err != nil {
		return err
	}
	text, err := platform.Matrix(platforms)
	if err != nil {
		return err
	}
	b.say(b.stdout, text+"\n")
	return nil
}

func (b buildTool) native(ctx context.Context, arguments []string) error {
	if err := parse(flagsOf("native"), arguments); err != nil {
		return err
	}
	here, err := b.here()
	if err != nil {
		return err
	}
	return b.builder().Native(ctx, here)
}

func (b buildTool) header(ctx context.Context, arguments []string) error {
	if err := parse(flagsOf("header"), arguments); err != nil {
		return err
	}
	return b.builder().Header(ctx)
}

func (b buildTool) library(ctx context.Context, arguments []string) error {
	if err := parse(flagsOf("library"), arguments); err != nil {
		return err
	}
	here, err := b.here()
	if err != nil {
		return err
	}
	path, err := b.builder().Library(ctx, here, "build")
	if err == nil {
		b.say(b.stderr, fmt.Sprintf("library: %s exports the functions of the ABI\n", path))
	}
	return err
}

func (b buildTool) duplication(ctx context.Context, arguments []string) error {
	if err := parse(flagsOf("dup"), arguments); err != nil {
		return err
	}
	text, err := quality.Duplication(ctx, b.runner, b.root)
	if err == nil {
		b.say(b.stdout, text+"\n")
	}
	return err
}
