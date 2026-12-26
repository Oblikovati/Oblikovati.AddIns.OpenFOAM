// SPDX-License-Identifier: GPL-3.0-or-later

// Package study holds the typed flow study, the one source that the later
// packages read to make a case.
package study

import (
	"fmt"
	"slices"
)

// PatchID names one flow patch: F0001 for a face, L0001 for a lid. An ID is
// never used again in one study.
type PatchID string

// PatchKind tells what a patch ID is for. It is "" for a text that is no patch ID.
type PatchKind string

// The kinds of patches.
const (
	PatchFace    PatchKind = "face"
	PatchOpening PatchKind = "opening"
)

// Kind reads the kind from the form of the ID, so it also works for the names of
// patches in a file of OpenFOAM, which can have other names too.
//
//	isLid := study.PatchID("L0001").Kind() == study.PatchOpening
func (id PatchID) Kind() PatchKind {
	prefix, _, ok := parsePatchID(id)
	if !ok {
		return ""
	}
	if prefix == 'L' {
		return PatchOpening
	}
	return PatchFace
}

// DomainKind tells which volume the fluid fills.
type DomainKind string

// The domain kinds.
const (
	DomainInternal  DomainKind = "internal"
	DomainFluidBody DomainKind = "fluidBody"
)

// ConditionKind is the intent of a boundary condition.
type ConditionKind string

// The condition kinds.
const (
	ConditionFlowRateInlet      ConditionKind = "flowRateInlet"
	ConditionMassFlowInlet      ConditionKind = "massFlowInlet"
	ConditionVelocityInlet      ConditionKind = "velocityInlet"
	ConditionTotalPressureInlet ConditionKind = "totalPressureInlet"
	ConditionPressureOutlet     ConditionKind = "pressureOutlet"
	ConditionFlowRateOutlet     ConditionKind = "flowRateOutlet"
	ConditionMassFlowOutlet     ConditionKind = "massFlowOutlet"
	ConditionSlipWall           ConditionKind = "slipWall"
	ConditionMovingWall         ConditionKind = "movingWall"
	ConditionRotatingWall       ConditionKind = "rotatingWall"
)

// Fluid is an incompressible fluid with constant properties.
type Fluid struct {
	Name                  string  `json:"name"`
	DensityKgM3           float64 `json:"densityKgM3"`
	KinematicViscosityM2S float64 `json:"kinematicViscosityM2S"`
}

// Opening is a patch through which fluid enters or leaves, at a loop of a face. When the body
// is the fluid, loop 0 means that the face itself is the opening. When the fluid is inside the
// part, loop 0 is the outline of the face, for example one end of the wall of a bore.
type Opening struct {
	Patch   PatchID      `json:"patch"`
	FaceKey string       `json:"faceKey"`
	Loop    int          `json:"loop"`
	Witness *LoopWitness `json:"witness,omitempty"` // nil when nobody measured the loop
}

// LoopWitness is the place and the size of a loop when the user selected it, and the
// number of holes that the face had. The number of a loop comes from the sizes of all
// loops of the face, so a change of the part can give the number to a different hole. The
// witness shows this.
type LoopWitness struct {
	CenterM [3]float64 `json:"centerM"` // area center of the lid
	AreaM2  float64    `json:"areaM2"`
	Holes   int        `json:"holes"` // all boundary loops of the face without one, the outline
}

// PatchBinding relates a face patch to the host face key.
type PatchBinding struct {
	Patch   PatchID `json:"patch"`
	FaceKey string  `json:"faceKey"`
}

// Condition is one boundary condition on one patch.
type Condition struct {
	ID        string        `json:"id"`
	Kind      ConditionKind `json:"kind"`
	Patch     PatchID       `json:"patch"`
	Value     Quantity      `json:"value"`
	Direction [3]float64    `json:"direction"`
	Origin    [3]float64    `json:"origin,omitzero"`
}

// LocalMeshSize sets a finer surface refinement level on one or more patches.
type LocalMeshSize struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Patches []PatchID `json:"patches"`
	Level   int       `json:"level"`
}

// MeshRequest is the mesh that the user asks for.
type MeshRequest struct {
	CellsAcrossOpening int             `json:"cellsAcrossOpening"`
	SurfaceLevel       int             `json:"surfaceLevel"`
	Layers             int             `json:"layers"`
	MaxCells           int             `json:"maxCells"`
	LayerGrowth        float64         `json:"layerGrowth"`
	LocalSizes         []LocalMeshSize `json:"localSizes,omitempty"`
	RefusedMesh        string          `json:"refusedMesh,omitempty"` // the key of a mesh that the user permits
}

// StopRules tell when the solver stops.
type StopRules struct {
	MaxIterations      int     `json:"maxIterations"`
	StableWindow       int     `json:"stableWindow"`
	ResidualTarget     float64 `json:"residualTarget"`
	StableTolerance    float64 `json:"stableTolerance"`
	VelocityRelaxation float64 `json:"velocityRelaxation,omitempty"`
}

// Study is the complete description of one simulation.
type Study struct {
	Format       int            `json:"format"`
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Domain       DomainKind     `json:"domain"`
	InsidePointM *[3]float64    `json:"insidePointM,omitempty"`
	Fluid        Fluid          `json:"fluid"`
	Faces        []PatchBinding `json:"faces,omitempty"`
	Openings     []Opening      `json:"openings,omitempty"`
	Conditions   []Condition    `json:"conditions,omitempty"`
	Mesh         MeshRequest    `json:"mesh"`
	Stop         StopRules      `json:"stop"`
	NextFace     int            `json:"nextFace"` // number of the last face ID that was given
	NextLid      int            `json:"nextLid"`  // number of the last lid ID that was given
}

// New returns an internal-flow study with the default mesh and stop rules.
//
//	s := study.New("S1", "Pipe")
func New(id, name string) Study {
	return Study{
		Format: EnvelopeFormat, ID: id, Name: name, Domain: DomainInternal,
		Mesh: MeshRequest{CellsAcrossOpening: 12, SurfaceLevel: 1, Layers: 3, LayerGrowth: 1.2, MaxCells: 2_000_000},
		Stop: StopRules{MaxIterations: 2000, StableWindow: 50, ResidualTarget: 1e-6, StableTolerance: 1e-3},
	}
}

// BindFace returns the patch ID of a CAD face, and makes one for a new face.
//
//	id := s.BindFace("face-a") // "F0001"
func (s *Study) BindFace(faceKey string) PatchID {
	i := slices.IndexFunc(s.Faces, func(b PatchBinding) bool { return b.FaceKey == faceKey })
	if i >= 0 {
		return s.Faces[i].Patch
	}
	s.NextFace++
	id := PatchID(fmt.Sprintf("F%04d", s.NextFace))
	s.Faces = append(s.Faces, PatchBinding{Patch: id, FaceKey: faceKey})
	return id
}

// AddOpening returns the patch ID of one loop of a face, and makes one for a
// new loop. See Opening for the meaning of loop 0.
//
//	id := s.AddOpening("face-a", 1) // "L0001"
func (s *Study) AddOpening(faceKey string, loop int) PatchID {
	i := slices.IndexFunc(s.Openings, func(o Opening) bool { return o.FaceKey == faceKey && o.Loop == loop })
	if i >= 0 {
		return s.Openings[i].Patch
	}
	s.NextLid++
	id := PatchID(fmt.Sprintf("L%04d", s.NextLid))
	s.Openings = append(s.Openings, Opening{Patch: id, FaceKey: faceKey, Loop: loop})
	return id
}

// IsWholeFace tells if an opening of this study is a face itself, and not a lid over a loop.
// The face is then no wall.
//
//	isWall := !s.IsWholeFace(s.Openings[0])
func (s Study) IsWholeFace(o Opening) bool { return o.Loop == 0 && s.Domain == DomainFluidBody }

// ConditionOn gives the first condition on a patch. It is false, with an empty condition, for a
// patch without one.
//
//	inlet, found := s.ConditionOn("L0001")
func (s Study) ConditionOn(patch PatchID) (Condition, bool) {
	i := slices.IndexFunc(s.Conditions, func(c Condition) bool { return c.Patch == patch })
	if i < 0 {
		return Condition{}, false
	}
	return s.Conditions[i], true
}

// SetWitness stores what the loop of an opening is like now. It does nothing for a patch
// ID that is no opening of the study.
//
//	s.SetWitness("L0001", study.LoopWitness{AreaM2: 7.85e-5, Holes: 1})
func (s *Study) SetWitness(patch PatchID, w LoopWitness) {
	for i, o := range s.Openings {
		if o.Patch == patch {
			s.Openings[i].Witness = &w
		}
	}
}

// RemoveOpening removes an opening. Its conditions stay, and Check reports
// them, so that no user input is lost without a message.
//
//	s.RemoveOpening("L0001")
func (s *Study) RemoveOpening(patch PatchID) {
	s.Openings = slices.DeleteFunc(s.Openings, func(o Opening) bool { return o.Patch == patch })
}
