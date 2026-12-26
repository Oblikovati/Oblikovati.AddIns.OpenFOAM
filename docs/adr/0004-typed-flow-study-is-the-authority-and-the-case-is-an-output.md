# The Typed Flow Study Is the Authority, and the Case Is an Output

A user interface that edits dictionaries needs a parser for the complete OpenFOAM language, with macros, includes, and code. It also puts boundary-type names in front of a designer. We keep one **typed Flow Study** as the only source. A deterministic Go generator writes the complete **Case** from it, in one direction. The generator records for each entry the study object that made it (the **source map**), so that an error in `0/U/boundaryField/F0003` opens the condition on the correct face.

## Considered Options

- **The case folder is the source, and the panels edit it:** Good for experts, but undo, document storage, units, face identity, and design points become difficult.
- **Two-way synchronization:** Rejected. A hand-written dictionary can say things that the study cannot, so each round trip loses data or stops.
- **Text templates with replaced words:** Rejected. A template hides errors in structure, and types cannot be checked. A small syntax tree with a writer has the same effort.

## Consequences

- An equal study gives byte-equal files. Golden tests are simple, and a digest finds stale results.
- An expert can export the case and continue outside. A change there does not come back. The export dialog says this.
- Features without a panel use the overlay (ADR-0005).
- The intent layer (for example **Flow rate inlet**) maps to a tested set of entries for all fields. Users see the OpenFOAM names in the preview.
