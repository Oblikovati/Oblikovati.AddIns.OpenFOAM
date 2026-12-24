// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"fmt"
	"path"
)

// The install folder of the Linux packages is /usr/lib/openfoam/openfoam<API>,
// and the launcher is <folder>/etc/openfoam. It sources the OpenFOAM environment
// and then runs its arguments. Examined with v2512 (Ubuntu 24.04 package in the
// image opencfd/openfoam-default:latest). That 2606 and 2612 have the same
// layout is an assumption until the solver tests run on them.
const (
	packageRoot   = "/usr/lib/openfoam"
	launcherPath  = "etc/openfoam"
	apiInfoPath   = "META-INFO/api-info"
	packagePrefix = "openfoam"
)

type nativeRuntime struct {
	root    string
	version Version
}

// NewNative is the installation in the folder root on this computer.
//
// Example: rt := foamrun.NewNative("/usr/lib/openfoam/openfoam2612", foamrun.Version{API: 2612})
func NewNative(root string, v Version) Runtime {
	return nativeRuntime{root: root, version: v}
}

func (n nativeRuntime) Label() string {
	return fmt.Sprintf("native %d %s", n.version.API, n.root)
}

func (n nativeRuntime) Version() Version { return n.version }

func (n nativeRuntime) Process(r Request) (ProcessSpec, error) {
	line, err := programLine(r)
	if err != nil {
		return ProcessSpec{}, err
	}
	argv := append([]string{path.Join(n.root, launcherPath)}, line...)
	return ProcessSpec{Argv: argv, Dir: r.CaseDir}, nil
}

// Explain reports why the folder is not a usable installation, or nil if it is
// one.
//
// Example: err := foamrun.Explain("/opt/openfoam12", probe)
func Explain(folder string, probe SystemProbe) error {
	_, err := inspectFolder(folder, probe)
	return err
}

func inspectFolder(folder string, probe SystemProbe) (Version, error) {
	if !isAbsolute(folder) {
		return Version{}, fmt.Errorf("installation folder %q: expected an absolute path", folder)
	}
	raw, err := probe.ReadFile(path.Join(folder, apiInfoPath))
	if err != nil {
		return Version{}, fmt.Errorf("installation folder %q: expected %s of an openfoam.com installation; "+
			"a build from openfoam.org (Foundation) has none: %w", folder, apiInfoPath, err)
	}
	version, err := ParseAPIInfo(raw)
	if err != nil {
		return Version{}, fmt.Errorf("installation folder %q: %w", folder, err)
	}
	if _, err := probe.ReadFile(path.Join(folder, launcherPath)); err != nil {
		return Version{}, fmt.Errorf("installation folder %q: expected the launcher %s: %w", folder, launcherPath, err)
	}
	return version, nil
}
