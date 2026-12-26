// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

// liveValues computes reported-value curves incrementally from opening pressure and flow rows.
type liveValues struct {
	series           []panels.Series
	pendingPressures map[float64]map[study.PatchID]float64
	pendingFlows     map[float64]map[study.PatchID]float64
}

func (lv *liveValues) add(s study.Study, pressures, flows map[study.PatchID][]foamlog.Row) {
	if len(pressures) > 0 {
		lv.recordRows(&lv.pendingPressures, pressures)
		lv.consumePressures(s)
	}
	if len(flows) > 0 {
		lv.recordRows(&lv.pendingFlows, flows)
		lv.consumeFlows(s)
	}
}

func (lv *liveValues) recordRows(pending *map[float64]map[study.PatchID]float64, incoming map[study.PatchID][]foamlog.Row) {
	if *pending == nil {
		*pending = map[float64]map[study.PatchID]float64{}
	}
	for patch, rows := range incoming {
		recordPatchRows(*pending, patch, rows)
	}
}

func recordPatchRows(pending map[float64]map[study.PatchID]float64, patch study.PatchID, rows []foamlog.Row) {
	for _, row := range rows {
		if len(row.Values) == 0 {
			continue
		}
		if pending[row.Time] == nil {
			pending[row.Time] = map[study.PatchID]float64{}
		}
		pending[row.Time][patch] = row.Values[0]
	}
}

func (lv *liveValues) consumePressures(s study.Study) {
	unit := s.PressureUnit()
	unitPa, err := study.PascalsOf(unit)
	if err != nil {
		return
	}
	if inlet, outlet, single := liveSinglePath(s); single {
		lv.consumePressureDrop(s, inlet, outlet, unit, unitPa)
		return
	}
	lv.consumeOpeningPressures(s, unit, unitPa)
}

func (lv *liveValues) consumePressureDrop(s study.Study, inlet, outlet study.PatchID, unit string, unitPa float64) {
	label := "Pressure drop (" + unit + ")"
	for _, t := range slices.Sorted(maps.Keys(lv.pendingPressures)) {
		vals := lv.pendingPressures[t]
		pIn, hasIn := vals[inlet]
		pOut, hasOut := vals[outlet]
		if !hasIn || !hasOut {
			continue
		}
		drop := casegen.PressurePa(pIn-pOut, s.Fluid.DensityKgM3) / unitPa
		lv.appendPoint(label, t, drop)
		delete(lv.pendingPressures, t)
	}
}

func (lv *liveValues) consumeOpeningPressures(s study.Study, unit string, unitPa float64) {
	refPa, err := casegen.ReferencePressurePa(s)
	if err != nil {
		return
	}
	names := liveOpeningNames(s)
	for _, t := range slices.Sorted(maps.Keys(lv.pendingPressures)) {
		lv.appendOpeningPressures(s, names, t, lv.pendingPressures[t], unit, unitPa, refPa)
		delete(lv.pendingPressures, t)
	}
}

func (lv *liveValues) appendOpeningPressures(s study.Study, names map[study.PatchID]string, t float64, vals map[study.PatchID]float64, unit string, unitPa, refPa float64) {
	for _, o := range s.Openings {
		if p, ok := vals[o.Patch]; ok {
			val := casegen.StudyPressurePa(p, s.Fluid.DensityKgM3, refPa) / unitPa
			lv.appendPoint("At "+names[o.Patch]+" ("+unit+")", t, val)
		}
	}
}

func (lv *liveValues) consumeFlows(s study.Study) {
	if len(s.Openings) == 0 {
		return
	}
	for _, t := range slices.Sorted(maps.Keys(lv.pendingFlows)) {
		vals := lv.pendingFlows[t]
		if len(vals) < len(s.Openings) {
			continue
		}
		inflow, net := liveFlowTotals(s.Openings, vals)
		if inflow > 0 {
			lv.appendPoint("Flow error (%)", t, 100*math.Abs(net)/inflow)
		}
		delete(lv.pendingFlows, t)
	}
}

func (lv *liveValues) appendPoint(name string, x, y float64) {
	if math.IsNaN(y) || math.IsInf(y, 0) {
		return
	}
	i := slices.IndexFunc(lv.series, func(s panels.Series) bool { return s.Name == name })
	if i < 0 {
		i = len(lv.series)
		lv.series = append(lv.series, panels.Series{Name: name})
	}
	curve := lv.series[i]
	curve.X, curve.Y = append(curve.X, x), append(curve.Y, y)
	lv.series[i] = thinned(curve)
}

func liveSinglePath(s study.Study) (inlet, outlet study.PatchID, single bool) {
	inlets, outlets := 0, 0
	for _, o := range s.Openings {
		if c, _ := s.ConditionOn(o.Patch); c.Kind.IsOutlet() {
			outlet = o.Patch
			outlets++
			continue
		}
		inlet = o.Patch
		inlets++
	}
	return inlet, outlet, inlets == 1 && outlets == 1
}

func liveOpeningNames(s study.Study) map[study.PatchID]string {
	names := make(map[study.PatchID]string, len(s.Openings))
	inlets, outlets := 0, 0
	for _, o := range s.Openings {
		if c, _ := s.ConditionOn(o.Patch); c.Kind.IsOutlet() {
			outlets++
			names[o.Patch] = fmt.Sprintf("Outlet %d", outlets)
			continue
		}
		inlets++
		names[o.Patch] = fmt.Sprintf("Inlet %d", inlets)
	}
	return names
}

func liveFlowTotals(openings []study.Opening, vals map[study.PatchID]float64) (inflow, net float64) {
	for _, o := range openings {
		flow := vals[o.Patch]
		inflow += max(0, -flow)
		net += flow
	}
	return inflow, net
}
