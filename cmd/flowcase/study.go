// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

func readStudy(path string) (study.Study, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return study.Study{}, fmt.Errorf("study file: %w", err)
	}
	s, err := study.Decode(raw)
	if err != nil {
		return study.Study{}, fmt.Errorf("study file %q: %w", path, err)
	}
	return s, nil
}

func readSnapshotFile(path string) (snap domain.Snapshot, err error) {
	file, err := os.Open(path)
	if err != nil {
		return domain.Snapshot{}, fmt.Errorf("snapshot file: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if snap, err = domain.ReadSnapshot(file); err != nil {
		return domain.Snapshot{}, fmt.Errorf("snapshot file %q: %w", path, err)
	}
	return snap, nil
}

// check prints the findings that need no geometry. Each one blocks a run.
func (t tool) check(_ context.Context, args arguments) verdict {
	s, err := readStudy(args.files[0])
	if err != nil {
		return refused(exitRefused, err)
	}
	return t.findings(study.Check(s))
}

func (t tool) findings(found []study.Finding) verdict {
	code := exitComplete
	for _, f := range found {
		fmt.Fprintf(t.stderr, "%s (%s): %s\n", f.Code, f.Target, f.Message)
		code = exitRefused
	}
	return verdict{code: code, body: findingsResult{append([]study.Finding{}, found...)}}
}

// ready reads the study and the snapshot of a command. A refusal is not nil for
// files that cannot be used and for a study with findings.
func (t tool) ready(args arguments) (study.Study, domain.Snapshot, *verdict) {
	s, err := readStudy(args.files[0])
	if err != nil {
		v := refused(exitRefused, err)
		return s, domain.Snapshot{}, &v
	}
	if found := study.Check(s); len(found) > 0 {
		v := t.findings(found)
		return s, domain.Snapshot{}, &v
	}
	snap, err := readSnapshotFile(args.files[1])
	if err != nil {
		v := refused(exitRefused, err)
		return s, snap, &v
	}
	return s, snap, nil
}

func exportedCase(s study.Study, snap domain.Snapshot, ranks int, window []int) (casegen.Case, casegen.ExportNotes, error) {
	in, err := casegen.NewInput(s, snap, ranks)
	if err != nil {
		return casegen.Case{}, casegen.ExportNotes{}, err
	}
	made, err := casegen.Generate(in)
	return made, casegen.NotesOf(in, window), err
}

// export writes the case into a folder. It needs no OpenFOAM.
func (t tool) export(_ context.Context, args arguments) verdict {
	s, snap, refusal := t.ready(args)
	if refusal != nil {
		return *refusal
	}
	made, notes, err := exportedCase(s, snap, args.ranks, t.window)
	if err != nil {
		return refused(exitRefused, err)
	}
	folder := args.files[2]
	err = casegen.WriteExport(folder, made, notes)
	if errors.Is(err, casegen.ErrExportFolder) {
		return refused(exitRefused, err)
	}
	if err != nil {
		return refused(exitFailed, err)
	}
	return verdict{code: exitComplete, body: exportResult{folder}}
}
