// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// planeFlag collects each -plane of a command line.
type planeFlag struct{ planes []casegen.PlaneSample }

// String is empty, because the flag has no standard value.
func (f *planeFlag) String() string { return "" }

// Set adds a plane: mid:0.05,0,0:1,0,0 or mid:0.05,0,0:1,0,0:0.04
func (f *planeFlag) Set(value string) error {
	parts := strings.Split(value, ":")
	if len(parts) != 3 && len(parts) != 4 {
		return fmt.Errorf("plane %q: expected NAME:X,Y,Z:NX,NY,NZ[:SIZE]", value)
	}
	origin, err := parsePoint(parts[1])
	if err != nil {
		return err
	}
	normal, err := parsePoint(parts[2])
	if err != nil {
		return err
	}
	sizeM, err := parseOptionalSize(value, parts)
	if err != nil {
		return err
	}
	f.planes = append(f.planes, casegen.PlaneSample{Name: parts[0], Origin: origin, Normal: normal, SizeM: sizeM})
	return nil
}

func parseOptionalSize(value string, parts []string) (float64, error) {
	if len(parts) < 4 {
		return 0, nil
	}
	size, err := strconv.ParseFloat(parts[3], 64)
	if err != nil {
		return 0, fmt.Errorf("plane %q: the limit is %q, expected a length in m such as 0.04", value, parts[3])
	}
	return size, nil
}

func parsePoint(text string) (domain.Point, error) {
	var point domain.Point
	numbers := strings.Split(text, ",")
	if len(numbers) != len(point) {
		return point, fmt.Errorf("%q has %d numbers, expected 3 numbers such as 0.05,0,0", text, len(numbers))
	}
	for axis, number := range numbers {
		value, err := strconv.ParseFloat(number, 64)
		if err != nil {
			return point, fmt.Errorf("%q in %q is not a number, expected 3 numbers such as 0.05,0,0", number, text)
		}
		point[axis] = value
	}
	return point, nil
}

// streamlineFlag collects each -streamlines of a command line.
type streamlineFlag struct{ sets []casegen.StreamlineSample }

// String is empty, because the flag has no standard value.
func (f *streamlineFlag) String() string { return "" }

// Set adds a set of streamlines: jet:L0001:40
func (f *streamlineFlag) Set(value string) error {
	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return fmt.Errorf("streamlines %q: expected NAME:PATCH:COUNT", value)
	}
	count, err := strconv.Atoi(parts[2])
	if err != nil {
		return fmt.Errorf("streamlines %q: the count is %q, expected a whole number", value, parts[2])
	}
	f.sets = append(f.sets, casegen.StreamlineSample{Name: parts[0], FromPatch: study.PatchID(parts[1]), Count: count})
	return nil
}

// forceFlag collects each -force of a command line.
type forceFlag struct{ groups []casegen.ForceSample }

// String is empty, because the flag has no standard value.
func (f *forceFlag) String() string { return "" }

// Set adds a force group: bore or bore:F0001,F0002
func (f *forceFlag) Set(value string) error {
	parts := strings.Split(value, ":")
	if len(parts) > 2 {
		return fmt.Errorf("force %q: expected NAME[:PATCH,PATCH,...]", value)
	}
	group := casegen.ForceSample{Name: parts[0]}
	if len(parts) == 2 {
		walls, err := parseWallPatches(value, parts[1])
		if err != nil {
			return err
		}
		group.Walls = walls
	}
	f.groups = append(f.groups, group)
	return nil
}

func parseWallPatches(flagValue, list string) ([]study.PatchID, error) {
	if list == "" {
		return nil, fmt.Errorf("force %q: expected NAME[:PATCH,PATCH,...]", flagValue)
	}
	raw := strings.Split(list, ",")
	walls := make([]study.PatchID, len(raw))
	for i, name := range raw {
		if name == "" {
			return nil, fmt.Errorf("force %q: expected NAME[:PATCH,PATCH,...]", flagValue)
		}
		walls[i] = study.PatchID(name)
	}
	return walls, nil
}
