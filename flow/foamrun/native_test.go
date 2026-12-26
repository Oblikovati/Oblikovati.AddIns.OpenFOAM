// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamrun"
)

func TestNativeParallelCommand(t *testing.T) {
	native := foamrun.NewNative("/opt/openfoam2612", foamrun.Version{API: 2612})
	got, err := native.Process(foamrun.Request{CaseDir: "/cases/s1", Program: "simpleFoam", Ranks: 4})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/opt/openfoam2612/etc/openfoam", "mpirun", "-np", "4", "simpleFoam", "-parallel"}
	if !slices.Equal(got.Argv, want) || got.Dir != "/cases/s1" || len(got.StopArgv)+len(got.KillArgv)+len(got.RemoveArgv) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestNativeSerialCommandKeepsTheArguments(t *testing.T) {
	native := foamrun.NewNative("/opt/openfoam2612", foamrun.Version{API: 2612})
	got, err := native.Process(foamrun.Request{
		CaseDir: "/cases/s1", Program: "snappyHexMesh", Args: []string{"-overwrite"}, Ranks: 1})
	want := []string{"/opt/openfoam2612/etc/openfoam", "snappyHexMesh", "-overwrite"}
	if err != nil || !slices.Equal(got.Argv, want) {
		t.Fatalf("got %q, %v", got.Argv, err)
	}
	if native.Label() != "native 2612 /opt/openfoam2612" || native.Version().API != 2612 {
		t.Fatalf("got label %q, version %+v", native.Label(), native.Version())
	}
}

func TestExplainAcceptsAnInstallation(t *testing.T) {
	system := newFakeSystem()
	system.install("/opt/openfoam2612", 2612)
	if err := foamrun.Explain("/opt/openfoam2612", system); err != nil {
		t.Fatal(err)
	}
}

func TestExplainNamesTheFault(t *testing.T) {
	system := newFakeSystem()
	system.files["/opt/broken/META-INFO/api-info"] = "api=x"
	system.files["/opt/nolauncher/META-INFO/api-info"] = "api=2612\npatch=0\n"
	for folder, want := range map[string]string{
		"relative/openfoam": "absolute",
		"/opt/openfoam12":   "openfoam.org",
		"/opt/broken":       "api=x",
		"/opt/nolauncher":   "etc/openfoam",
	} {
		err := foamrun.Explain(folder, system)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), folder) {
			t.Errorf("folder %q: got %v, want an error with %q", folder, err, want)
		}
	}
}
