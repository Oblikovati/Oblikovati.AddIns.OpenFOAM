// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"math"
	"slices"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// codeNotTangent is the finding for a moving wall that would push fluid through itself.
const codeNotTangent = "condition.notTangent"

// checkWallMotion refuses a moving wall whose direction is not in each part of its
// face. The solver gives the fluid the velocity of the wall, also the part that goes
// through the wall. Around a bore this flow in and out is balanced, so no result after
// the solve shows it. The directions must be valid: study.Check finds the others.
func checkWallMotion(s study.Study, snap domain.Snapshot) []study.Finding {
	var findings []study.Finding
	for _, c := range s.Conditions {
		if c.Kind != study.ConditionMovingWall || c.Value.Value == 0 { // a wall that stands moves nothing
			continue
		}
		face := faceWithPatch(s, snap, c.Patch)
		tilt := domain.MotionTilt(face, domain.Point(unitDirection(c.Direction)))
		if tilt == 0 {
			continue
		}
		message := fmt.Sprintf("condition %q moves %s (CAD face %q) in the direction %v, and a part of the face is %.1f degrees away from it: expected a direction along each part of the face, for example the axis of a cylinder",
			c.ID, c.Patch, face.Key, c.Direction, tilt*180/math.Pi)
		if face.Axis == nil {
			message += ". If it is the axis, the facets are too coarse or too irregular to show it: use finer facets"
		}
		findings = append(findings, study.Finding{Code: codeNotTangent, Target: c.ID, Message: message})
	}
	return findings
}

// faceWithPatch gives a face without facets when the snapshot does not have it.
// domain.Assemble tells the reason.
func faceWithPatch(s study.Study, snap domain.Snapshot, patch study.PatchID) domain.Face {
	bound := slices.IndexFunc(s.Faces, func(b study.PatchBinding) bool { return b.Patch == patch })
	if bound < 0 {
		return domain.Face{}
	}
	i := slices.IndexFunc(snap.Faces, func(f domain.Face) bool { return f.Key == s.Faces[bound].FaceKey })
	if i < 0 {
		return domain.Face{}
	}
	return snap.Faces[i]
}
