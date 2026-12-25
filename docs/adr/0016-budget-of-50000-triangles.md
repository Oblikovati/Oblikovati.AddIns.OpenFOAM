# A Budget of 50,000 Triangles for Results

ADR-0015 permits 100,000 triangles for all results together, because one call with this number needed 0.20 s. In the complete workflow, the window stopped for longer. The budget is now **50,000 triangles**. This replaces only the budget of ADR-0015: results stay in the lane `overlay`.

## Measurements

All measurements are from 2026-12-25, in the live desktop with the software renderer.

**One surface without a solver.** The pause is the longest time that a second program waited for an answer of the window after `clientGraphics.set`. It contains the first pictures with the surface and not only the call, so it is not the same quantity as in ADR-0015. Each cell has the three calls in their order.

| Triangles | Digits of each number | JSON | Pause of calls 1, 2, 3 | Pause after the legend, calls 1, 2, 3 |
|---:|---:|---:|---|---|
| 88,000 | 17 | 4.9 MB | 870, 558, 586 ms | 445, 145, 129 ms |
| 88,000 | 7 | 3.2 MB | 409, 428, 431 ms | 158, 151, 142 ms |
| 88,000 | 5 | 2.9 MB | 731, 474, 395 ms | 150, 140, 133 ms |
| 44,000 | 17 | 2.4 MB | 445, 274, 311 ms | 93, 101, 99 ms |
| 44,000 | 7 | 1.6 MB | 404, 269, 263 ms | 92, 95, 90 ms |
| 44,000 | 5 | 1.4 MB | 387, 257, 257 ms | 95, 99, 90 ms |
| 22,000 | 17 | 1.2 MB | 231, 177, 171 ms | 79, 65, 78 ms |
| 22,000 | 7 | 0.8 MB | 225, 146, 165 ms | 64, 77, 78 ms |
| 22,000 | 5 | 0.7 MB | 217, 150, 150 ms | 74, 73, 72 ms |

The rows are in the order of the test. The 870 ms are from the first surface of that desktop, so they can contain work that occurs only one time. A user sees a first call. Flow sends 7 digits.

**The complete workflow with the budget of 100,000.** `TestLargeResultIsReducedAndQuick` solves a pipe with 128,664 triangles at the wall, and the view got 88,710 of them. The test permits a pause of 1 s.

| Run | Digits | Longest pause | Result |
|---:|---:|---:|---|
| 1 | 17 | 816 ms | pass |
| 2 | 17 | 924 ms | pass |
| 3 | 17 | 744 ms | pass |
| 4 | 17 | 1182 ms | **fail** |
| 5 | 7 | 704 ms | pass |
| 6 | 7 | 1356 ms | **fail** |
| 7 | 7 | 827 ms | pass |
| 8 | 7 | 684 ms | pass |
| 9 | 7 | 787 ms | pass |

The load of the computer was high: 22 to 37 on 32 threads where we recorded it. **The cause of the high values is not proven.** The load can be the cause, but a user can also have other programs that use the processor. With one half of the triangles, the second and third calls needed approximately 40 % less time.

## Considered Options

- **Keep 100,000 triangles:** Rejected. 2 of 9 runs were above 1 s.
- **Increase the limit of the test:** Rejected. A person feels a pause of 1 s, and the number of the test does not change that.
- **Binary buffers in the API:** Not now. They need a change of the host and of the API. ADR-0010 keeps the option.

## Consequences

- A surface between 50,000 and 100,000 triangles is now reduced also, and the legend says "reduced". The colors show less detail. The numbers of the legend, the table, and the report still come from the complete data.
- The limit of 1 s stays. [The verification of the workbench](../verification/workbench.md) gives the runs with the new budget.
