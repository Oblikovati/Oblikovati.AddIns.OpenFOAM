// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"oblikovati.org/flow/flow/study"
)

// ExportNotes are the facts of a study that the files for a person need and
// that a Case does not have.
type ExportNotes struct {
	StudyName   string
	DensityKgM3 float64
	Versions    []int // the version window of the engine
	Patches     []ExportPatch
}

// ExportPatch relates a patch to its CAD face.
type ExportPatch struct {
	ID      study.PatchID
	FaceKey string
	AreaM2  float64
}

// NotesOf gives the notes of the case that Generate makes from in.
//
//	notes := casegen.NotesOf(in, foamrun.TestedWindow)
func NotesOf(in Input, versions []int) ExportNotes {
	faceKeys := map[study.PatchID]string{}
	for _, b := range in.Study.Faces {
		faceKeys[b.Patch] = b.FaceKey
	}
	for _, o := range in.Study.Openings {
		faceKeys[o.Patch] = o.FaceKey
	}
	notes := ExportNotes{StudyName: in.Study.Name, DensityKgM3: in.Study.Fluid.DensityKgM3, Versions: slices.Clone(versions)}
	for _, r := range in.Surface.Regions {
		notes.Patches = append(notes.Patches, ExportPatch{ID: r.Patch, FaceKey: faceKeys[r.Patch], AreaM2: r.AreaM2})
	}
	return notes
}

// ErrExportFolder is the refusal of a target that is not a new or empty folder.
var ErrExportFolder = errors.New("expected a new folder in an existing folder, or an empty folder")

// WriteExport writes a case that runs without this engine into a new or empty
// folder, with Allrun, patches.txt, and README.txt. After an error, the files
// and folders that it made are removed.
//
//	err := casegen.WriteExport("/home/ana/pipe-case", made, casegen.NotesOf(in, window))
func WriteExport(folder string, c Case, notes ExportNotes) error {
	if c.Ranks < 1 {
		return fmt.Errorf("the case is for %d ranks, expected 1 or more", c.Ranks)
	}
	target, err := openExportFolder(folder)
	if err != nil {
		return err
	}
	if err := target.addExport(c, notes); err != nil {
		return errors.Join(err, target.undo())
	}
	return nil
}

func (f *exportFolder) addExport(c Case, notes ExportNotes) error {
	for _, file := range c.Files {
		if err := f.add(file, 0o644); err != nil {
			return err
		}
	}
	// Allrun is the last file: an export that a kill cut short cannot be started.
	added := []struct {
		file File
		mode fs.FileMode
	}{{patchesFile(notes), 0o644}, {readmeFile(c, notes), 0o644}, {allrunFile(c.Ranks), 0o755}}
	for _, a := range added {
		if err := f.add(a.file, a.mode); err != nil {
			return err
		}
	}
	return nil
}

// exportFolder knows what it made, so that it can remove that and nothing else.
type exportFolder struct {
	root string
	made []string
}

func openExportFolder(folder string) (*exportFolder, error) {
	err := os.Mkdir(folder, 0o755)
	if err == nil {
		return &exportFolder{root: folder, made: []string{folder}}, nil
	}
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, fmt.Errorf("export folder %q: %w: %w", folder, ErrExportFolder, err)
	}
	if !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("export folder %q: %w: expected a folder that can be made", folder, err)
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("export folder %q: %w: %w", folder, ErrExportFolder, err)
	}
	if len(entries) > 0 {
		return nil, fmt.Errorf("export folder %q has %d entries: %w", folder, len(entries), ErrExportFolder)
	}
	return &exportFolder{root: folder}, nil
}

// add writes one new file. It never writes over a file.
func (f *exportFolder) add(file File, mode fs.FileMode) error {
	local := filepath.FromSlash(file.Path)
	if !filepath.IsLocal(local) {
		return fmt.Errorf("case file %q: expected a path in the case folder", file.Path)
	}
	if err := f.addFolders(filepath.Dir(local)); err != nil {
		return fmt.Errorf("folder of the case file %q: %w", file.Path, err)
	}
	path := filepath.Join(f.root, local)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("case file %q: %w", file.Path, err)
	}
	f.made = append(f.made, path)
	_, err = out.Write(file.Content)
	if err := errors.Join(err, out.Close()); err != nil {
		return fmt.Errorf("case file %q: %w", file.Path, err)
	}
	return nil
}

func (f *exportFolder) addFolders(local string) error {
	if local == "." {
		return nil
	}
	path := f.root
	for _, part := range strings.Split(local, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		if slices.Contains(f.made, path) {
			continue
		}
		if err := os.Mkdir(path, 0o755); err != nil {
			return err
		}
		f.made = append(f.made, path)
	}
	return nil
}

// undo removes in the opposite order, so that each folder is empty at its turn.
func (f *exportFolder) undo() error {
	var faults []error
	for _, path := range slices.Backward(f.made) {
		faults = append(faults, os.Remove(path))
	}
	return errors.Join(faults...)
}
