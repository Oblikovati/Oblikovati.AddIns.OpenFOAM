// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"slices"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
)

// ResultLegend is the ID of the legend of ResultClient.
const ResultLegend = "flow.legend"

const (
	// cardLetters is the number of letters in one line of the card. The host cuts a longer line.
	cardLetters = 22
	// nameLetters leaves room on the card for the state of the result and for its numbers.
	nameLetters = 30
	cutMark     = "..."
)

// Legend is the legend of Result. After a new name or a new state of the result it is
// enough by itself, because the colors stay the same. Values are the unreduced values across
// all visible layers.
//
// The colors have two directions only when there are values on both sides of the reference. The
// two directions then have the same length, so equal distances from the reference have colors of
// the same strength. An end of these colors can be no value of the result, so the legend also has
// the largest and the smallest value.
//
//	legend := picture.Legend(values, shown, total > picture.Budget)
func Legend(values []float64, s Shown, reduced bool) wire.ViewportLegendSpec {
	var low, high float64
	if len(values) > 0 {
		low, high = slices.Min(values), slices.Max(values)
	}
	legend := wire.ViewportLegendSpec{
		ID: ResultLegend, ClientID: ResultClient, Title: legendTitle(s, reduced), Unit: s.Unit,
		MapperName: types.ColormapViridis, Min: low, Max: high, Placement: types.LegendUpperLeft,
	}
	if low < s.Reference && s.Reference < high {
		reach := max(high-s.Reference, s.Reference-low)
		legend.MapperName, legend.Min, legend.Max = types.ColormapCoolWarm, s.Reference-reach, s.Reference+reach
		legend.ShowPeak, legend.PeakValue, legend.MinValue = true, &high, &low
	}
	return legend
}

// legendTitle has the quantity, the study, and each word about the state that the user must
// know. A result without a remark is complete and belongs to the study as it is now.
func legendTitle(s Shown, reduced bool) string {
	words := append(strings.Fields(s.Title+","), strings.Fields(shortName(s.Study))...)
	for _, state := range states(s, reduced) {
		words[len(words)-1] += ","
		words = append(words, state) // it stays in one line
	}
	return cardLines(words, "["+s.Unit+"]")
}

func states(s Shown, reduced bool) []string {
	var found []string
	switch {
	case s.Running:
		found = append(found, "Running")
	case s.Outcome != pipeline.Complete:
		found = append(found, panels.OutcomeText(s.Outcome))
	}
	if doubt := panels.FreshnessText(s.Freshness); doubt != "" {
		found = append(found, doubt)
	}
	if s.BadMesh {
		found = append(found, "bad mesh")
	}
	if reduced {
		found = append(found, "reduced")
	}
	return found
}

// shortName cuts a long name and not the words after it, which tell the state of the result.
func shortName(name string) string {
	letters := []rune(name)
	if len(letters) <= nameLetters {
		return name
	}
	return strings.TrimSpace(string(letters[:nameLetters-len(cutMark)])) + cutMark
}

// cardLines puts the words in lines for the card. The host writes the unit after the title, so
// the last line has room for it.
func cardLines(words []string, unit string) string {
	var text strings.Builder
	used := 0
	for _, word := range append(splitLong(words), unit) {
		size := len([]rune(word))
		if used > 0 && used+1+size > cardLetters {
			text.WriteString("\n")
			used = 0
		} else if used > 0 {
			text.WriteString(" ")
			used++
		}
		text.WriteString(word)
		used += size
	}
	return strings.TrimSuffix(strings.TrimSuffix(text.String(), unit), " ")
}

func splitLong(words []string) []string {
	var parts []string
	for _, word := range words {
		for letters := range slices.Chunk([]rune(word), cardLetters) {
			parts = append(parts, string(letters))
		}
	}
	return parts
}
