// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"encoding/xml"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
)

// drawnIcon is what the icon guide of the host asks of each icon.
type drawnIcon struct {
	Role  string     `xml:"role,attr"`
	Title string     `xml:"title"`
	Desc  string     `xml:"desc"`
	Text  []struct{} `xml:"text"`
	Layer []struct {
		ID    string `xml:"id,attr"`
		Class string `xml:"class,attr"`
		Shape []struct {
			XMLName xml.Name
		} `xml:",any"`
	} `xml:"g"`
}

func TestIconsHaveTheTwoLayers(t *testing.T) {
	view := viewOf(solvedPipe(pipeline.Complete))
	icons := map[string]string{"inspector": panels.Inspector(view).IconSVG}
	collectIcons(panels.Tree(view).Nodes, icons)
	if len(icons) < 11 {
		t.Fatalf("got only the icons of %d rows", len(icons))
	}
	for row, source := range icons {
		var icon drawnIcon
		if err := xml.Unmarshal([]byte(source), &icon); err != nil {
			t.Fatalf("%s: %v in %q", row, err, source)
		}
		var layers []string
		for _, layer := range icon.Layer {
			layers = append(layers, layer.ID)
			if len(layer.Shape) == 0 || !strings.Contains(layer.Class, "s-") {
				t.Errorf("%s: the layer %q has %d shapes and the class %q, want a shape and a color of the theme", row, layer.ID, len(layer.Shape), layer.Class)
			}
		}
		if want := []string{"layer-body", "layer-accent"}; !slices.Equal(layers, want) || icon.Role != "img" || icon.Title == "" || icon.Desc == "" || len(icon.Text) != 0 {
			t.Errorf("%s: got the layers %q in %s, want %q, a title, and a description", row, layers, source, want)
		}
	}
}

func collectIcons(rows []wire.BrowserNodeSpec, icons map[string]string) {
	for _, row := range rows {
		icons[row.ID] = row.IconSVG
		collectIcons(row.Children, icons)
	}
}
