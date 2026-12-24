# Expert Overlay instead of Edited Files

Experts need entries that the panels do not have. If they edit generated files, the next generation removes the change, or we must merge text. We store these changes as a **Case Overlay** in the study: a list of file, entry path, and value. The generator applies the list last to its syntax tree. OpenFOAM dictionaries can also run code (`codeStream`, `#calc`, `coded` types, `systemCall`, extra `libs`). A document from a different person could therefore run a program on the computer of the user. The overlay **refuses these entries by default**.

## Considered Options

- **Free edit of the generated files:** Rejected. The change is lost, or the study does not agree with the case.
- **No expert access:** Rejected. OpenFOAM users would leave the add-in at the first special need.
- **Permit code with a warning in all cases:** Rejected. Automation and shared documents would then become a way to run code.

## Consequences

- The local user can permit code entries for one study on one computer. This permission is in the user settings and not in the document.
- The automation interface cannot give this permission.
- An overlay entry without a target is an error, so a change of the study cannot silently disable it.
- When many users overlay the same entry, this is evidence for a new field in a panel.
