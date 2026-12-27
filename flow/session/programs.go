// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"cmp"
	"slices"

	"oblikovati.org/flow/flow/foamrun"
)

// programs is the OpenFOAM installations of this computer that Flow can use.
type programs struct {
	found     []foamrun.Runtime
	chosen    string // the label of one of them, or ""
	searching bool
	problem   string // about an installation that Flow cannot use, when there is no other
}

func (p programs) labels() []string {
	var labels []string
	for _, r := range p.found {
		labels = append(labels, r.Label())
	}
	return labels
}

// choose keeps the program for the time of this session.
func (p *programs) choose(label string) {
	if slices.Contains(p.labels(), label) {
		p.chosen = label
	}
}

// toRun gives the program that the user chose, or the reason why there is none.
func (p programs) toRun() (program foamrun.Runtime, reason string) {
	i := slices.IndexFunc(p.found, func(r foamrun.Runtime) bool { return r.Label() == p.chosen })
	switch {
	case i >= 0:
		return p.found[i], ""
	case p.searching:
		return nil, saySearching
	}
	return nil, cmp.Or(p.problem, sayNoProgram)
}

func (p programs) chosenVersion() int {
	r, reason := p.toRun()
	if reason != "" || r == nil {
		return 0
	}
	return r.Version().API
}

// searchPrograms starts no search while one goes on, or after one that found a program. The
// user can install a program and then open the workbench again.
func (s *studio) searchPrograms() {
	if s.programs.searching || len(s.programs.found) != 0 {
		return
	}
	s.programs.searching = true
	running, probe, window := s.running, s.deps.Probe, s.deps.Window
	s.aside("the search for OpenFOAM", func() func() {
		found := usable(foamrun.Discover(running, probe, ""), window)
		return s.request(failedShow, func() error {
			s.programs = found
			return s.show()
		})
	})
}

// usable chooses the first installation, because Discover has the best one first.
func usable(installed []foamrun.Runtime, window foamrun.Window) programs {
	var p programs
	for _, r := range installed {
		if err := window.Accept(r.Version()); err != nil {
			p.problem = "Flow cannot use " + err.Error() + "."
			continue
		}
		p.found = append(p.found, r)
	}
	if len(p.found) != 0 {
		p.chosen, p.problem = p.found[0].Label(), ""
	}
	return p
}
