// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/studybook"
)

// Control IDs for the results display controls in the inspector.
const (
	ControlQuantity  = "view.quantity"
	ControlShowWalls = "view.walls"
)

type quantityChoice struct {
	quantity studybook.Quantity
	label    string
}

var quantityChoices = []quantityChoice{
	{studybook.Pressure, "Pressure"},
	{studybook.Speed, "Velocity"},
	{studybook.Shear, "Wall shear stress"},
}

func quantityOptions() []string {
	options := make([]string, len(quantityChoices))
	for i, c := range quantityChoices {
		options[i] = c.label
	}
	return options
}

func quantityLabel(q studybook.Quantity) string {
	for _, c := range quantityChoices {
		if c.quantity == q {
			return c.label
		}
	}
	return quantityChoices[0].label
}

func editQuantity(entry *studybook.Entry, text string) error {
	i := slices.IndexFunc(quantityChoices, func(c quantityChoice) bool { return c.label == text })
	if i < 0 {
		return fmt.Errorf("%q: expected one of %s", text, strings.Join(quantityOptions(), ", "))
	}
	entry.Views.Quantity = quantityChoices[i].quantity
	return nil
}

func editShowWalls(entry *studybook.Entry, text string) error {
	shown, err := strconv.ParseBool(strings.TrimSpace(text))
	if err != nil {
		return fmt.Errorf("%q: expected \"true\" or \"false\"", text)
	}
	entry.Views.NoWalls = !shown
	return nil
}

func viewControls(f form) []wire.PanelControlSpec {
	views := f.study.Entry.Views
	qty := views.EffectiveQuantity()
	controls := grid("views", []field{
		{"Quantity", f.choice(ControlQuantity, quantityOptions(), quantityLabel(qty))},
	})
	controls = append(controls, f.locked(client.PanelCheckBox(ControlShowWalls, "Walls", !views.NoWalls)))
	if qty == studybook.Shear {
		controls = append(controls, client.PanelLabel("shearOnlyWalls", textShearOnlyWalls))
	}
	for _, item := range viewItems(views) {
		controls = append(controls, client.PanelLabel("view."+item.id, viewLine(item, qty, f.study.MissingViews[item.id])))
	}
	return controls
}

func viewLine(item viewItem, qty studybook.Quantity, reason string) string {
	if reason != "" {
		return item.name + " — Missing: " + reason
	}
	if qty == studybook.Shear && item.hiddenOnShear {
		return item.name + " — hidden for wall shear stress"
	}
	return item.name + " (" + item.kind + ")"
}
