// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamrun"
)

// Store is the folder with one case for each study. Open it with OpenStore.
type Store struct{ root string }

// OpenStore makes the folder root when it is not there. The root is an absolute
// path that OpenFOAM and a container engine can read.
//
//	store, err := pipeline.OpenStore("/home/ana/.local/share/oblikovati-flow/cases")
func OpenStore(root string) (Store, error) {
	if err := foamrun.CheckCasePath(root); err != nil {
		return Store{}, err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return Store{}, fmt.Errorf("case store: %w", err)
	}
	// Two paths to the same folder must give the same lock, and OpenFOAM writes the
	// real path in its messages.
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return Store{}, fmt.Errorf("case store: %w", err)
	}
	return Store{root: resolved}, foamrun.CheckCasePath(resolved)
}

// CaseFolder is the folder of the case of a study. The study ID is a part of the
// path, so it has only ASCII letters, digits, "-", and "_".
//
//	folder, err := store.CaseFolder(s.ID)
func (s Store) CaseFolder(studyID string) (string, error) {
	if s.root == "" {
		return "", errors.New("the case store has no folder, expected a store from OpenStore")
	}
	if studyID == "" || strings.ContainsFunc(studyID, refusedInID) {
		return "", fmt.Errorf("study ID %q: expected one or more ASCII letters, digits, and the characters - and _", studyID)
	}
	return filepath.Join(s.root, studyID), nil
}

func refusedInID(r rune) bool {
	letter := 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
	return !letter && !strings.ContainsRune("0123456789-_", r)
}

// CaseSize is the number of bytes in the case folder of a study, and false when the study has
// none. It makes no folder. The root is that of OpenStore.
//
//	bytes, found, err := pipeline.CaseSize(root, s.ID)
func CaseSize(root, studyID string) (bytes int64, found bool, err error) {
	folder, err := Store{root: root}.CaseFolder(studyID)
	if err != nil {
		return 0, false, err
	}
	bytes, err = sizeOf(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("size of the case of the study %s: %w", studyID, err)
	}
	return bytes, true, nil
}

func sizeOf(folder string) (bytes int64, err error) {
	err = filepath.WalkDir(folder, func(_ string, entry fs.DirEntry, fault error) error {
		if fault != nil || entry.IsDir() {
			return fault
		}
		info, fault := entry.Info()
		if fault == nil {
			bytes += info.Size()
		}
		return fault
	})
	return bytes, err
}

// RemoveCase removes the case folder of a study with all results, and the rests of runs that
// did not end. It waits for a run of this process, and a run of a different one is an error.
//
//	err := store.RemoveCase(s.ID)
func (s Store) RemoveCase(studyID string) error {
	release, err := s.Lock(studyID)
	if err != nil {
		return err
	}
	defer release()
	folder, err := s.CaseFolder(studyID)
	if err != nil {
		return err
	}
	return errors.Join(removeHalfCases(folder), os.RemoveAll(folder))
}

// newCaseMark is in the name of a folder whose case is not complete. A study ID
// cannot have a dot, so the name is never that of a case.
const newCaseMark = ".new-"

// replaceCase writes a case into a new folder and gives it the name of the study
// when it is complete. A generation that stops thus leaves no half case, and no
// file of an older run stays. The caller has the lock of the study.
func (s Store) replaceCase(studyID string, files []casegen.File) (string, error) {
	folder, err := s.CaseFolder(studyID)
	if err != nil {
		return "", err
	}
	if err := removeHalfCases(folder); err != nil {
		return "", err
	}
	made, err := os.MkdirTemp(s.root, studyID+newCaseMark)
	if err != nil {
		return "", fmt.Errorf("new case of the study %s: %w", studyID, err)
	}
	if err := writeCase(made, files); err != nil {
		return "", errors.Join(err, os.RemoveAll(made))
	}
	return folder, exchangeFolder(folder, made)
}

func exchangeFolder(old, made string) error {
	if err := os.RemoveAll(old); err != nil {
		return errors.Join(fmt.Errorf("remove the old case: %w", err), os.RemoveAll(made))
	}
	if err := os.Rename(made, old); err != nil {
		return fmt.Errorf("name the new case: %w", err)
	}
	return nil
}

func removeHalfCases(folder string) error {
	halves, err := filepath.Glob(folder + newCaseMark + "*")
	if err != nil {
		return fmt.Errorf("search half cases of %s: %w", folder, err)
	}
	for _, half := range halves {
		if err := os.RemoveAll(half); err != nil {
			return fmt.Errorf("remove a half case: %w", err)
		}
	}
	return nil
}

func writeCase(folder string, files []casegen.File) error {
	for _, file := range files {
		if !filepath.IsLocal(filepath.FromSlash(file.Path)) {
			return fmt.Errorf("case file %q: expected a path in the case folder", file.Path)
		}
		path := filepath.Join(folder, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("folder of the case file %q: %w", file.Path, err)
		}
		if err := os.WriteFile(path, file.Content, 0o600); err != nil {
			return fmt.Errorf("case file %q: %w", file.Path, err)
		}
	}
	return nil
}
