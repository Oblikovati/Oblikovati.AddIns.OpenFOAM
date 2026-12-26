# A Budget of 50,000 Triangles for Results

ADR-0015 permits 100,000 triangles for all results together, because one call with this number needed 0.20 s. In the workflow, the window stops for longer when it draws a surface. The budget is now **50,000 triangles**. This replaces only the budget of ADR-0015: results stay in the lane `overlay`.

**The budget has an effect only on the drawing of a result.** The window also stops when the workbench opens for the first time. That pause has a different cause, and this decision does not make it shorter.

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

The rows are in the order of the test. The 870 ms are from the first surface of that desktop, so they can contain work that occurs only one time. Flow sends 7 digits.

**The drawing in the workflow, with both budgets.** `TestLargeResultIsReducedAndQuick` solves a pipe with 128,664 triangles at the wall. It ran 8 times, with the two budgets one after the other. The code was equal except for the budget. The test permits a pause of 1 s in each part.

| OpenFOAM | Budget | In the view | Opening | Run | Drawing | Result |
|---|---:|---:|---:|---:|---:|---|
| v2606 | 50,000 | 46,760 | 675 ms | 178 ms | **408 ms** | pass |
| v2606 | 100,000 | 88,710 | 789 ms | 186 ms | **699 ms** | pass |
| v2612 | 50,000 | 46,760 | 798 ms | 248 ms | **493 ms** | pass |
| v2612 | 100,000 | 88,710 | 958 ms | 231 ms | **719 ms** | pass |
| v2606 | 50,000 | 46,760 | 776 ms | 223 ms | **434 ms** | pass |
| v2606 | 100,000 | 88,710 | 1122 ms | 264 ms | **732 ms** | **fail** in the opening |
| v2612 | 50,000 | 46,760 | 827 ms | 263 ms | **442 ms** | pass |
| v2612 | 100,000 | 88,710 | 803 ms | 289 ms | **758 ms** | pass |

The mean pause of the drawing is 444 ms with 50,000 and 727 ms with 100,000. A second measurement drew the same result again and again in one desktop, 6 times with each budget. It gave 395 to 602 ms (mean 455 ms) and 679 to 876 ms (mean 777 ms), and the smaller budget was quicker in each pair.

**The opening.** Its pause is the first frame after the first call with the lids and the arrows, 29 kB. The second opening in the same desktop needs 0.09 s. We sent small drawings to new desktops with the workbench closed. The first text of a desktop stopped the window for 0.45 s to 0.63 s, and the first clear surface for 0.22 s. The next ones made no long pause. The desktop thus does this work one time, also without Flow, and the size of a result has no effect on it.

**The earlier runs.** The first 9 runs of the test, with the budget of 100,000, gave one number for all parts together: 816, 924, 744, 1182, 704, 1356, 827, 684, and 787 ms. The first 4 had 17 digits and the others 7. Two of them are above 1 s. They did not record the part, so **the cause of these two is not proven**. 6 more runs with 50,000 triangles, also with one number, gave 649, 739, 747, 754, 1105, and 1460 ms. In 5 of them, the longest pause was at the opening, also for the 1460 ms. The 1105 ms started 4 s before the picture was there, which is near the drawing.

**The load.** Other programs used the computer. The load was 14 to 94 on 32 threads where we recorded it, and the runs with 1105 ms and 1460 ms were in the time with the highest load. The load can make a pause longer, but we did not measure this apart.

## Considered Options

- **Keep 100,000 triangles:** Rejected. The drawing alone then needs 0.7 s to 0.9 s, which leaves almost no reserve below 1 s.
- **Increase the limit of the test:** Rejected. A person feels a pause of 1 s, and the number of the test does not change that.
- **Binary buffers in the API:** Not now. They need a change of the host and of the API. ADR-0010 keeps the option.

## Consequences

- A surface between 50,000 and 100,000 triangles is now reduced also, and the legend says "reduced". The colors show less detail. The numbers of the legend, the table, and the report still come from the complete data.
- The limit of 1 s stays for each part. The opening is near it, so the test can still fail on a computer with a high load. Only a change of the desktop, or an arrow without a text, can make the opening shorter.
- [The verification of the workbench](../verification/workbench.md) gives the runs with the new budget.
