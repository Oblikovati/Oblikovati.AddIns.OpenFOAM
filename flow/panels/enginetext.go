// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/study"
)

// quotedText is a text that the engine wrote with %q. An ID can have quotes and brackets in it.
const quotedText = `"(?:\\.|[^"\\])*"`

const patchText = `[FL][0-9]{4,}`

// The engine puts these parts into its texts. A user knows no ID of a condition, a patch, or a
// face. All are in one expression, so that a name that replaced an ID is never read again: a
// name of the user can look like an ID.
var (
	leadingCode = regexp.MustCompile(`^[a-z]+\.[a-zA-Z]+: `)
	engineNames = regexp.MustCompile(strings.Join([]string{
		` \((?:condition|(?:loop [0-9]+ of the )?CAD face) ` + quotedText + `(?: of kind [a-zA-Z]+)?\)`,
		`\b[a-z]+\.[a-zA-Z]+ \([^()"]*\): `,
		`(?:\bopening (?P<owner>` + patchText + `): )?\bcondition (?:ID )?(?P<condition>` + quotedText + `)(?: on patch ` + patchText + `)?`,
		`\b(?:the )?(?:CAD )?face (?P<face>` + quotedText + `)`,
		`(?P<before>\b(?:the )?(?:opening |patch ))?\b(?P<patch>` + patchText + `)\b`,
	}, "|"))
)

// The names of things that are not in the study any more.
const (
	earlierOpening   = "an earlier opening"
	earlierCondition = "an earlier condition"
)

// EngineText puts the names of the user into a text of the engine: a reason, a warning, or the
// refusal of a study. It removes the codes and the IDs.
//
//	text := panels.EngineText(`opening L0001 (condition "C-L0001") has no flow`, s) // opening Inlet 1 has no flow
func EngineText(text string, s study.Study) string {
	return userNames{s, openingNames(openingsOf(s))}.in(text)
}

// EngineSentence is EngineText as a sentence of its own, for example below a control.
//
//	fault := panels.EngineSentence("the lid is not flat", s) // The lid is not flat.
func EngineSentence(text string, s study.Study) string {
	return engineSentence(text, userNames{s, openingNames(openingsOf(s))})
}

// userNames has the names of the openings in the study of a text.
type userNames struct {
	study    study.Study
	openings map[study.PatchID]string
}

func (n userNames) in(text string) string {
	text = leadingCode.ReplaceAllLiteralString(text, "")
	return engineNames.ReplaceAllStringFunc(text, n.replace)
}

// replace gives "" for a part that only repeats in brackets what the text names already.
func (n userNames) replace(part string) string {
	found := engineNames.FindStringSubmatch(part)
	group := func(name string) string { return found[engineNames.SubexpIndex(name)] }
	switch {
	case group("owner") != "":
		return n.ofPatch(study.PatchID(group("owner")))
	case group("condition") != "":
		return n.ofCondition(group("condition"))
	case group("face") != "":
		return n.ofFace(group("face"))
	case group("patch") != "":
		return n.withWord(group("before"), study.PatchID(group("patch")))
	}
	return ""
}

func (n userNames) ofPatch(patch study.PatchID) string {
	if patch.Kind() == study.PatchFace {
		return "face " + strings.TrimLeft(string(patch[1:]), "0")
	}
	return cmp.Or(n.openings[patch], earlierOpening)
}

// withWord keeps "opening" before a name, but not before a thing that has no name any more.
func (n userNames) withWord(before string, patch study.PatchID) string {
	name := n.ofPatch(patch)
	if name == earlierOpening || strings.HasSuffix(before, "patch ") {
		return name
	}
	return before + name
}

func (n userNames) ofCondition(quoted string) string {
	id, err := strconv.Unquote(quoted)
	i := conditionIndex(n.study, id)
	if err != nil || i < 0 {
		return earlierCondition
	}
	patch := n.study.Conditions[i].Patch
	if patch.Kind() == study.PatchFace {
		return "the condition of " + n.ofPatch(patch)
	}
	return n.ofPatch(patch)
}

func (n userNames) ofFace(quoted string) string {
	key, err := strconv.Unquote(quoted)
	if err != nil {
		return "the face"
	}
	for _, f := range n.study.Faces {
		if f.FaceKey == key {
			return n.ofPatch(f.Patch)
		}
	}
	return "the face"
}

// engineSentence makes a sentence for the user from a reason or a warning of the engine.
func engineSentence(text string, names userNames) string {
	text = names.in(text)
	if text == "" {
		return ""
	}
	return strings.ToUpper(text[:1]) + strings.TrimSuffix(text[1:], ".") + "."
}
