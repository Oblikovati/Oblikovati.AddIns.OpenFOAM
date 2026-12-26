// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Version is the openfoam.com API number, for example 2612, and its patch level.
type Version struct {
	API   int `json:"api"`
	Patch int `json:"patch"`
}

// ParseAPIInfo reads the text of META-INFO/api-info.
//
// Example: v, err := foamrun.ParseAPIInfo([]byte("api=2612\npatch=0\n"))
func ParseAPIInfo(raw []byte) (Version, error) {
	v := Version{API: -1, Patch: -1}
	for _, line := range strings.Fields(string(raw)) {
		if !v.readLine(line) {
			return Version{}, apiInfoError(raw)
		}
	}
	if v.API <= 0 || v.Patch < 0 {
		return Version{}, apiInfoError(raw)
	}
	return v, nil
}

// readLine sets the field that line names. A field that is already set, another
// key, or a value that is not a natural number is refused.
func (v *Version) readLine(line string) bool {
	key, value, _ := strings.Cut(line, "=")
	number, err := strconv.ParseUint(value, 10, 31)
	field := map[string]*int{"api": &v.API, "patch": &v.Patch}[key]
	if err != nil || field == nil || *field != -1 {
		return false
	}
	*field = int(number)
	return true
}

func apiInfoError(raw []byte) error {
	return fmt.Errorf("api-info %q: expected the two lines \"api=<number>\" and \"patch=<number>\"", raw)
}

// Window is the set of API numbers that the engine is tested with.
type Window []int

// TestedWindow is the version window of the engine.
var TestedWindow = Window{2606, 2612}

// Accept reports a version outside the window as an error. The patch level does
// not matter.
//
// Example: err := foamrun.TestedWindow.Accept(runtime.Version())
func (w Window) Accept(v Version) error {
	if slices.Contains(w, v.API) {
		return nil
	}
	tested := make([]string, len(w))
	for i, api := range w {
		tested[i] = strconv.Itoa(api)
	}
	return fmt.Errorf("OpenFOAM version %d: expected one of %s", v.API, strings.Join(tested, ", "))
}
