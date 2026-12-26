// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
)

// PatchCount is one patch of a mesh with its type and its number of faces.
type PatchCount struct {
	Name, Type string
	Faces      int
}

// foamToken finds the comments too, so that a bracket in a comment does not count.
var foamToken = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|"(?:[^"\\]|\\.)*"|[{}();]|[^\s{}();"]+`)

// PatchCounts reads constant/polyMesh/boundary. The file has the number of its
// patches, thus a cut file is an error.
//
//	patches, err := pipeline.PatchCounts(boundaryFile)
func PatchCounts(boundary io.Reader) ([]PatchCount, error) {
	raw, err := io.ReadAll(boundary)
	if err != nil {
		return nil, fmt.Errorf("read the boundary of the mesh: %w", err)
	}
	cursor := &tokenCursor{}
	for _, token := range foamToken.FindAllString(string(raw), -1) {
		if token[0] != '/' {
			cursor.tokens = append(cursor.tokens, token)
		}
	}
	return cursor.patchList()
}

// tokenCursor gives "" after the last token.
type tokenCursor struct{ tokens []string }

func (c *tokenCursor) next() string {
	if len(c.tokens) == 0 {
		return ""
	}
	token := c.tokens[0]
	c.tokens = c.tokens[1:]
	return token
}

func (c *tokenCursor) skipPast(end string) {
	for token := c.next(); token != end && token != ""; token = c.next() {
	}
}

func (c *tokenCursor) expect(want string) error {
	if got := c.next(); got != want {
		return fmt.Errorf("boundary of the mesh: got %q, expected %q", got, want)
	}
	return nil
}

func (c *tokenCursor) patchList() ([]PatchCount, error) {
	count, err := c.patchNumber()
	if err != nil {
		return nil, err
	}
	var patches []PatchCount
	for range count {
		patch, err := c.patch()
		if err != nil {
			return nil, err
		}
		patches = append(patches, patch)
	}
	return patches, c.expect(")")
}

func (c *tokenCursor) patchNumber() (int, error) {
	first := c.next()
	if first == "FoamFile" {
		c.skipPast("}")
		first = c.next()
	}
	count, err := strconv.Atoi(first)
	if err != nil {
		return 0, fmt.Errorf("boundary of the mesh: got %q, expected the number of patches", first)
	}
	return count, c.expect("(")
}

func (c *tokenCursor) patch() (PatchCount, error) {
	patch := PatchCount{Name: c.next(), Faces: -1}
	if err := c.expect("{"); err != nil {
		return PatchCount{}, err
	}
	for word := c.next(); word != "}"; word = c.next() {
		value := c.next()
		if value == "" {
			return PatchCount{}, fmt.Errorf("boundary of the mesh: the file ends in the patch %q, expected a \"}\"", patch.Name)
		}
		patch.set(word, value)
		if value != ";" {
			c.skipPast(";")
		}
	}
	if patch.Faces < 0 {
		return PatchCount{}, fmt.Errorf("boundary of the mesh: the patch %q has no entry nFaces with a number of 0 or more", patch.Name)
	}
	return patch, nil
}

// set leaves Faces below 0 for a value that is not a number.
func (p *PatchCount) set(word, value string) {
	switch word {
	case "type":
		p.Type = value
	case "nFaces":
		if faces, err := strconv.Atoi(value); err == nil {
			p.Faces = faces
		}
	}
}
