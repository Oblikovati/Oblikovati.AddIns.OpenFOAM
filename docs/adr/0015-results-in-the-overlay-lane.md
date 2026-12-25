# Results in the Overlay Lane, with a Budget of 100,000 Triangles

> [ADR-0016](0016-budget-of-50000-triangles.md) replaces the budget. The lane stays.

The walls of an internal flow are inside a solid part, so the part hides its own result. We measured the options in the live desktop (`next/live`, commit 2c4865d44, software renderer) on 2026-12-25. The graphics lane `overlay` draws over the solid and keeps the depth order between its own triangles. The user sees the flow walls in the part, and the document does not change. Results use this lane.

| Triangles in one set | JSON | Time of `clientGraphics.set` | Time of `updateScalars` |
|---:|---:|---:|---:|
| 20,000 | 0.65 MB | 0.06 s | 0.04 s |
| 50,000 | 1.7 MB | 0.11 s | 0.04 s |
| 100,000 | 3.6 MB | 0.20 s | 0.07 s |
| 200,000 | 7.2 MB | 0.41 s | 0.10 s |

The host decodes a call on its window thread, so the window stops for this time. We set the budget at **100,000 triangles** for all results together.

## Considered Options

- **Hide the body (`body.setVisible`):** Rejected. It is an edit of the document with an undo step.
- **Clip the view:** Rejected as the default. It cuts the result also. The user can still use the section view of the host.
- **A transparent body:** The host has no method for it that leaves the document unchanged.
- **Binary buffers in the API:** Not necessary for this budget. ADR-0010 keeps the option.

## Consequences

- A surface above the budget is reduced, and the legend says so. Numbers in the report always come from the complete data.
- The host lights the colors and uses 8 bits for each channel. A color on a tilted face is darker than in the legend. The user reads exact numbers from the table and from probes, and not from the color.
- A legend stays after its graphics are deleted. The add-in deletes the two together.
