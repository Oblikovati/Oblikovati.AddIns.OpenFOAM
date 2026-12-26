# Views in the Book, and Samples by Stock Programs

Results in Oblikovati Flow are explored through **Views** — walls, **Sections**, **Streamline Sets**, **Probes**, and **Force Groups** — without running a new solve. Two architectural decisions govern where views live and which OpenFOAM programs compute their fields.

## Decision 1: Views Are Beside the Study and Change No Digest

Each entry in the study book (`studybook.Entry`) holds a `Views` field beside `Study`, and `RunSummary` holds `ViewValues` beside `Values`. Neither `Views` nor `ViewValues` is part of `study.Study`, so neither enters `study.Study.Digest()`.

- Adding, moving, hiding, or removing a **View**, or changing the displayed quantity (pressure, velocity, wall shear stress), never marks a solved result **Stale**.
- Saving and reopening a document keeps all configured views and the last run's probe and force values (`ViewValues`).
- Comparing a displayed picture with its run (`isOf`) and checking whether a case on disk is already in the document (`isSaved`) ignore `ViewValues`, so keeping a probe or computing a force neither drops the active picture nor re-offers the disk result.
- A view whose referenced opening or face is gone is omitted from the picture and marked **Missing** on its own tree row; the study itself stays valid and ready to run.

## Decision 2: Shear Stress and Forces Come from `simpleFoam -postProcess`

Wall shear stress (`wallShearStress`) and wall forces (`forces`) are computed on demand from the solved case by starting the solver program in post-processing mode (`simpleFoam -postProcess -dict <file> -fields '(p U phi)' -latestTime`), and not during the solve run.

- Stock `postProcess` cannot evaluate `wallShearStress` or `forces` because it does not construct the turbulence model in the object registry ("Unable to find turbulence model in the database", exit code 1 on v2606 and v2612).
- `simpleFoam -postProcess` constructs the turbulence model and completes in 0.2 to 0.3 s on the reference pipe.
- Placing `wallShearStress` with `writeFields false` before `surfaces` in the same request dictionary samples the field without modifying the time folder of the solved case.
- Non-shear requests sample both `p` and `U` via stock `postProcess`, so switching between pressure and velocity starts no OpenFOAM program.

## Considered Options

- **Store views inside `study.Study`:** Rejected. Changing a section plane or switching from pressure to velocity would alter the study digest or require an ad-hoc exclusion list inside `study.Digest()`, coupling visualization state to the solver contract (ADR-0004).
- **Compute `wallShearStress` and `forces` during every solve run:** Rejected. Every solve would pay for fields the user may never inspect, and changing a force group or axis would require a new solve instead of a sub-second post-processing call.
- **Keep views only in memory:** Rejected. Reopening a document would lose sections, streamlines, probes, and force groups, and a recipient of the document would not see the reported probe and force values.

## Consequences

- Older study books without `views` or `viewValues` remain valid (ADR-0013).
- A copy of a study copies its `Views` independently so the user does not recreate views for a variant.
- Each view receives a monotonic identifier (`V0001`, `V0002`, ...) that is never reused after removal.
- Wall shear stress is only defined on wall patches; selecting it hides sections and streamlines and samples only the walls.
