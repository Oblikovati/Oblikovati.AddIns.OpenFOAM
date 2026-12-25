# Enter the Workbench from the Model Browser

The Design System wants a workbench that opens from the **Environments** gallery and closes with a **Finish** button in the ribbon. The live desktop (`next/live`, commit 2c4865d44) accepts these registrations, but its window draws none of them: no tab, no button, no gallery, no Finish. It does draw browser panes, dockable windows, task panels, legends, and the layout of an active environment. We therefore give each action of the workbench a place that the window draws, and we also register the environment and the commands as the contract says.

## Considered Options

- **Only the ribbon:** Rejected. No person could open the workbench.
- **Wait for the host:** Rejected. All other parts of the workbench work today.
- **A window that is always open:** Rejected. The Design System does not permit a window at a cold start.

## Consequences

- The **Flow** pane is a tab beside the **Model** browser. Before the first use, it has one line: **Open Flow workbench**. This is not a window, and it does not come to the front by itself.
- Inside the workbench, the tree has the studies, the inspector has the buttons, and **Finish Flow** is in the header of the inspector.
- Each button starts a command with a registered ID. When the host draws the ribbon, the same commands appear there without a change of the add-in.
- A command cannot be removed from the host. The add-in reads `commands.list` first and registers only the missing commands.
- A disabled command still sends `command.started`. Each handler thus checks the state of the study itself.
