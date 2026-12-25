// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"slices"

	"oblikovati.org/api/wire"
)

// SelectNode selects a row of a browser pane, as a click of the user does. It panics for a
// row that is not in the pane.
//
//	desk.SelectNode("flow.tree", "study/SABC/fluid")
func (d *Desk) SelectNode(pane, node string) {
	d.change(func() {
		d.mustHaveNode(pane, node)
		announce(d, wire.BrowserNodeEvent{Type: wire.EventBrowserNode, Pane: pane, Node: node, Gesture: "select"})
	})
}

// ChooseNodeMenu chooses an item in the context menu of a row. It panics for an item that the
// user cannot choose.
//
//	desk.ChooseNodeMenu("flow.tree", "flow", "finish")
func (d *Desk) ChooseNodeMenu(pane, node, item string) {
	d.change(func() {
		menu := d.mustHaveNode(pane, node).Menu
		if !slices.ContainsFunc(menu, func(m wire.BrowserMenuItem) bool { return m.ID == item && !m.Disabled }) {
			panic(fmt.Sprintf("the row %q has the menu %+v, expected the item %q in it", node, menu, item))
		}
		announce(d, wire.BrowserNodeEvent{Type: wire.EventBrowserNode, Pane: pane, Node: node, Gesture: "menu", MenuItem: item})
	})
}

// Prompt gives an open question of an add-in, and false when no such question is open.
//
//	question, open := desk.Prompt("flow.delete")
func (d *Desk) Prompt(id string) (wire.ShowPromptArgs, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	i := promptIndex(d.prompts, id)
	if i < 0 {
		return wire.ShowPromptArgs{}, false
	}
	return d.prompts[i], true
}

// AnswerPrompt presses a button of an open question. It panics for a button that is not there.
//
//	desk.AnswerPrompt("flow.delete", "Keep")
func (d *Desk) AnswerPrompt(id, answer string) {
	d.change(func() {
		i := promptIndex(d.prompts, id)
		if i < 0 || !slices.Contains(d.prompts[i].Buttons, answer) {
			panic(fmt.Sprintf("the question %q with the button %q is not open, expected one of %+v", id, answer, d.prompts))
		}
		d.prompts = slices.Delete(d.prompts, i, i+1)
		announce(d, wire.PromptAnsweredEvent{Type: wire.EventPromptAnswered, ID: id, Answer: answer})
	})
}

func promptIndex(prompts []wire.ShowPromptArgs, id string) int {
	return slices.IndexFunc(prompts, func(p wire.ShowPromptArgs) bool { return p.ID == id })
}

// showPrompt has one window for each ID, also when an add-in asks again. Remembered answers
// are not in this fake.
func (d *Desk) showPrompt(args wire.ShowPromptArgs) (wire.ShowPromptResult, error) {
	if isBlank(args.ID) || isBlank(args.Message) || len(args.Buttons) == 0 {
		return wire.ShowPromptResult{}, fmt.Errorf("id %q, message %q, %d buttons: expected an id, a message and one or more buttons", args.ID, args.Message, len(args.Buttons))
	}
	if promptIndex(d.prompts, args.ID) < 0 {
		d.prompts = append(d.prompts, args)
	}
	return wire.ShowPromptResult{}, nil
}

// Select replaces the selection of the window. A face is "face:<key>".
//
//	desk.Select("face:end-0")
func (d *Desk) Select(references ...string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.selection = references
}

func (d *Desk) selected(noArguments) (wire.SelectionResult, error) {
	return wire.SelectionResult{Count: len(d.selection), Refs: d.selection}, nil
}

func (d *Desk) mustHaveNode(pane, id string) wire.BrowserNodeSpec {
	node, found := findNode(d.panes[pane].Nodes, id)
	if !found {
		panic(fmt.Sprintf("the pane %q has no row %q, expected one of %+v", pane, id, d.panes[pane].Nodes))
	}
	return node
}

func findNode(nodes []wire.BrowserNodeSpec, id string) (wire.BrowserNodeSpec, bool) {
	for _, n := range nodes {
		if n.ID == id {
			return n, true
		}
		if found, ok := findNode(n.Children, id); ok {
			return found, true
		}
	}
	return wire.BrowserNodeSpec{}, false
}
