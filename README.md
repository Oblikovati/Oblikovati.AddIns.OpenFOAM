# Oblikovati Flow

Flow and heat-transfer studies on [Oblikovati](https://github.com/Oblikovati) CAD models. The add-in uses an unmodified OpenFOAM® installation from openfoam.com as its solver.

**Status:** planning. The repository has the specification and no program code yet.

- [Features and user stories](docs/features/INDEX.md)
- [Architecture decisions](docs/adr/)
- [Roadmap](docs/superpowers/plans/2026-12-24-roadmap.md)
- [First implementation plan](docs/superpowers/plans/2026-12-24-internal-laminar-flow.md)
- [Glossary](GLOSSARY.md)

## Design in Short

```text
CAD faces ──► Flow Study ──► Case files ──► OpenFOAM processes
   ▲          (in .opd)      (generated)     native, container
   │                                              │
   └── colors, sections, reported values ◄── monitors, sampled surfaces
```

A fatal error in the solver ends a study and not the CAD session. The user works with CAD faces and user units. An expert can export a normal OpenFOAM case at any time.

## License and Trademark

GPL-3.0-or-later. See [LICENSE](LICENSE).

OPENFOAM® is a registered trademark of OpenCFD Limited, producer and distributor of the OpenFOAM software via [www.openfoam.com](https://www.openfoam.com/). This offering is not approved or endorsed by OpenCFD Limited.
