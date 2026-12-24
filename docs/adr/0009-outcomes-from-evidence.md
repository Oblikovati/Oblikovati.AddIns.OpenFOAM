# Outcomes from Evidence and Not from the Exit Code

In the spike, a diverged case ended with **exit code 0** and an inlet pressure of `1.9e21`. A sampling run with a missing dictionary entry also gave exit code 0 and no streamlines. An add-in that trusts the exit code would show these results as good. Each **Stage** therefore has an evidence rule, and only this rule gives the **Outcome**: Complete, Not Converged, Diverged, Stopped, or Failed.

## Considered Options

- **Exit code and a search for "FATAL":** Rejected. It misses divergence, no convergence, and missing files.
- **Let the user judge the residual curves:** Rejected as the only method. A designer cannot be expected to do this.

## Consequences

- Evidence for each stage: expected files with content, no fatal block, finite and bounded values, mass balance, residual targets, and reported values that are stable in the last iterations.
- The outcome goes with each number: legend, report, parameter, design point, and hand-off.
- **Not Converged** results stay usable for the user, with the mark. No hand-off accepts them without a confirmation.
- The two failures of the spike are permanent tests.
