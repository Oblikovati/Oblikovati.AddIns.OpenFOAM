// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const workflowFolder = ".github/workflows/"

// workflowFault refuses a commit whose workflow files differ from those on main. GitHub refuses
// a release on such a commit, and the token of a workflow cannot get the right for it.
func (p Pipeline) workflowFault(ctx context.Context, source Source) error {
	names, err := p.changedWorkflows(ctx, source)
	if err == nil && len(names) > 0 {
		err = fmt.Errorf("the workflow files %q differ from those on main, expected no difference: GitHub refuses a release on this commit. "+
			"Correct workflow files on main first, then start the release again", names)
	}
	return err
}

// changedWorkflows gives each file that is different, additional, or absent.
func (p Pipeline) changedWorkflows(ctx context.Context, source Source) ([]string, error) {
	files, err := p.workflowsOfCommit(ctx, source.Revision)
	onMain, otherErr := p.workflowsOnMain(ctx, source.Repository)
	if err := errors.Join(err, otherErr); err != nil {
		return nil, err
	}
	all := maps.Clone(onMain)
	maps.Copy(all, files)
	return slices.DeleteFunc(slices.Sorted(maps.Keys(all)), func(name string) bool { return files[name] == onMain[name] }), nil
}

// workflowsOfCommit gives the ID of the content of each workflow file.
func (p Pipeline) workflowsOfCommit(ctx context.Context, revision string) (map[string]string, error) {
	text, err := p.output(ctx, "git", "ls-tree", "-r", revision, "--", workflowFolder)
	files := map[string]string{}
	for line := range strings.Lines(text) {
		entry, name, _ := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		if fields := strings.Fields(entry); len(fields) == 3 {
			files[name] = fields[2]
		}
	}
	return files, err
}

func (p Pipeline) workflowsOnMain(ctx context.Context, repository string) (map[string]string, error) {
	var answer struct {
		Truncated bool
		Tree      []struct{ Path, Type, SHA string }
	}
	address := "repos/" + repository + "/git/trees/main?recursive=1"
	raw, err := p.ask(ctx, address)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return nil, notTheAnswer(address, err)
	}
	if answer.Truncated {
		return nil, fmt.Errorf("GitHub cut the list of the %d files on main, expected the complete one", len(answer.Tree))
	}
	files := map[string]string{}
	for _, entry := range answer.Tree {
		if entry.Type == "blob" && strings.HasPrefix(entry.Path, workflowFolder) {
			files[entry.Path] = entry.SHA
		}
	}
	return files, nil
}
