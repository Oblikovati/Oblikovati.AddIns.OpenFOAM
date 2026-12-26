# ADR-0020 — Outermost-Rim Rule for Openings

## Context

In internal flow (feature F03.2), an opening closes a planar rim of a solid body with a lid whose normal points out of the fluid. At an internal step where a narrow port opens into a wider chamber, the dihedral angles at the rim look identical to an exterior pipe end: the narrow bore is on one side and the wider space opens on the other.

The earlier `roomInFront` check flagged any opening whenever empty space existed in front of the lid and any vertex of the solid extended farther along the lid's outward normal. That axis-extent test worked on straight pipes and stepped bores, but it also produced false `opening.frontInPart` warnings on true exterior openings located on an inner face of an L-shaped part (`AngleSnapshot`), a U-channel, or next to a taller boss or flange.

## Decision

1. **Lateral-enclosure outermost-rim check:** For each candidate point `p` along the lid's outward normal (at the standard `seedDepths` fractions of the hydraulic diameter, with a free path from the lid and in empty space outside the solid), cast evenly spaced lateral rays from `p` in the plane perpendicular to the lid's outward normal out beyond the full reach of the part.
   - If **any** lateral ray escapes to infinity without intersecting a CAD face of the solid, the space in front of the lid is exterior space, the rim is an **outermost rim**, and the opening gets **no** `opening.frontInPart` warning (`room = 0`).
   - If **every** lateral ray intersects a CAD face of the solid, the space in front of the lid is laterally enclosed by solid walls (such as a stepped bore or deep counterbore), and the opening keeps its `opening.frontInPart` warning when the enclosed room fits at least one surface cell (`room >= cellM`).

2. **Rotation-invariant lateral frame:** Anchor the lateral ray frame `(u, v)` to the lid's own outward normal and the first non-degenerate chord of `lid.Vertices`, and measure ray reach as the maximum Euclidean distance from `p` to any face vertex plus one diameter. Rigid rotations of the part rotate the rays identically and produce identical results.

3. **Warning, not refusal:** Enclosed internal ports (deep counterbores and stepped chambers) remain permitted with `opening.frontInPart`. A designer who wants to terminate the flow domain on a counterbore floor where a fitting seats can still run the study after seeing the warning. Shallow chamfers or countersinks narrower than `0.125 * D` stay outside the first probe point and produce no warning.

## Considered Options

- **Keep the axial-extent heuristic:** Rejected. Real manifolds and brackets routinely have exterior ports on inner faces of L- or U-shaped bodies, where spurious warnings erode trust.
- **Refuse all non-outermost rims:** Rejected. Valid engineering studies sometimes place an inlet or outlet on a counterbore floor or intermediate step face.
- **World-axis lateral rays (X/Y/Z):** Rejected. Rays aligned to world axes change with part orientation and violate rotation invariance.

## Consequences

- True exterior openings on L-shapes, U-channels, and next to taller bosses receive no `opening.frontInPart` warning.
- Stepped bores and deep counterbores continue to warn with `opening.frontInPart` and remain selectable and runnable.
- The check is deterministic and invariant under any rigid rotation of the part.
