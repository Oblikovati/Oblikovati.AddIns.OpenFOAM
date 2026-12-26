# Versioned Automation Methods for Hand-Offs between Add-Ins

Add-ins have different licenses and releases, so they must not import the code of each other. OpenVSP ADR-0010 and the Generative add-in already use `AddIns.CallAutomation` with JSON. We use the same method. Flow has public **`flow.*` methods with a format number**, replies at once with a job number, and does the work on its workers. Flow accepts the present Generative `FlowStudy` without a change of its format. Each hand-off also has a file with the same content, for a host or a sibling that cannot do the call.

## Considered Options

- **Shared Go module with types for all add-ins:** Postponed. It couples the releases. It becomes useful when three add-ins use one format, and then it belongs in `Oblikovati.API`.
- **Direct file exchange only:** Works today, but the user must find and open files.
- **One solver add-in for all physics (extend Elmer):** Rejected. Elmer has a flow solver, but its add-in has no turbulence model in the source that was examined. The two add-ins complete each other.

## Consequences

- **Note of 2026-12-25:** the list of the methods is the standard one of `Oblikovati.API` v0.172.0. Flow answers the reserved method `automation.describe` and has no list of its own. The format number of a method is in its JSON Schema.
- The receiver checks each entry. A face key that does not resolve makes one opening incomplete and does not refuse the study.
- A hand-off is data. It cannot have a program name, a path outside the case store, or dictionary text.
- The method depends on Oblikovati#4415. A commit for it exists outside the `rust` branch. The file path is the fallback.
- CalculiX needs a new method for face loads (related: CalculiX#77), and Generative needs a target choice for Flow. Each is a change in the repository of that add-in.
