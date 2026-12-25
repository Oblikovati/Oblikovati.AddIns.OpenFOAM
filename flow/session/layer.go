// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"reflect"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hostlink"
)

// drawing is the content of a layer in one document. The legend gives the colors their range, so
// the two are always together.
type drawing struct {
	graphics wire.SetClientGraphicsArgs
	legend   *wire.ViewportLegendSpec // nil for graphics without a legend
}

// layer is one group of graphics in the view, with its legend. The group belongs to a document,
// and the host changes only the document in front. The host tells a change of the document after
// it, so the group of a document behind goes when that document comes to the front again.
type layer struct {
	group  string
	legend string             // the ID, or "" for a group that never has a legend
	drawn  map[uint64]drawing // for each document that can have the group; empty when its content is not known
}

// show sends only a difference.
func (l *layer) show(link hostlink.Link, document uint64, d drawing) error {
	before, drawn := l.drawn[document]
	if len(d.graphics.Nodes) == 0 && drawn {
		return l.hide(link)
	}
	if len(d.graphics.Nodes) == 0 || drawn && reflect.DeepEqual(before, d) {
		return nil
	}
	return l.send(link, document, before, d)
}

// send looks after the call which document is in front, because the user can change it while the
// drawing is on its way. It is then in the wrong document and goes away. The event of the change
// draws what is correct.
func (l *layer) send(link hostlink.Link, document uint64, before, d drawing) error {
	l.note(document, drawing{})
	err := d.put(link, before)
	front, found, frontErr := link.ActiveDocument()
	if found {
		l.note(front.ID, drawing{})
	}
	if err = errors.Join(err, frontErr); err != nil {
		return err
	}
	if front.ID != document {
		return l.hide(link)
	}
	l.note(document, d)
	return nil
}

func (l *layer) note(document uint64, d drawing) {
	if l.drawn == nil {
		l.drawn = map[uint64]drawing{}
	}
	l.drawn[document] = d
}

func (d drawing) put(link hostlink.Link, before drawing) error {
	graphics := link.Client().Graphics()
	if !reflect.DeepEqual(before.graphics, d.graphics) {
		if _, err := graphics.Set(d.graphics); err != nil {
			return err
		}
	}
	if d.legend == nil || reflect.DeepEqual(before.legend, d.legend) {
		return nil
	}
	_, err := graphics.SetLegend(*d.legend)
	return err
}

// hide removes the group from the document in front, when it can be there. That of a document
// behind it goes when the document comes to the front, because the host has no call for it.
func (l *layer) hide(link hostlink.Link) error {
	if len(l.drawn) == 0 {
		return nil
	}
	front, found, err := link.ActiveDocument()
	if err != nil || !found {
		return err
	}
	if _, drawn := l.drawn[front.ID]; !drawn {
		return nil
	}
	return l.remove(link, front.ID)
}

// wipe is hide for the end of the workbench. It also removes what an earlier session left.
func (l *layer) wipe(link hostlink.Link) error {
	front, found, err := link.ActiveDocument()
	if err != nil || !found {
		return err
	}
	return l.remove(link, front.ID)
}

func (l *layer) remove(link hostlink.Link, front uint64) error {
	err := errors.Join(link.Client().Graphics().Delete(l.group), l.removeLegend(link))
	if err == nil {
		delete(l.drawn, front)
	}
	return err
}

// removeLegend reads the list first, because the host refuses the end of an unknown legend. The
// host keeps a legend whose graphics are gone.
func (l *layer) removeLegend(link hostlink.Link) error {
	if l.legend == "" {
		return nil
	}
	graphics := link.Client().Graphics()
	listed, err := graphics.Legends()
	if slices.ContainsFunc(listed.Legends, func(one wire.ViewportLegendSpec) bool { return one.ID == l.legend }) {
		_, err = graphics.DeleteLegend(l.legend)
	}
	return err
}
