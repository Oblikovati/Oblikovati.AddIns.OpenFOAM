# Enter the Workbench from the Menu of the Part

The Design System wants a workbench that opens from the **Environments** gallery and closes with a **Finish** button in the ribbon, and it permits no surface at a cold start. The live desktop (`next/live`, commit 2c4865d44) accepts these registrations, but its window draws none of them: no tab, no button, no gallery, no Finish. It does draw the context menu of the Model browser, browser panes, dockable windows, task panels, legends, and the layout of an active environment. We therefore enter the workbench from the context menu of the part, and all surfaces of Flow exist only while the workbench is open. We also register the environment and the commands as the contract says.

## Measurements

We loaded the add-in in the live desktop on 2026-12-25.

- A browser pane that is made while the **Home** page is shown floats as a window over the ribbon. It stays there, also after a document opens.
- A browser pane that is made while a document is open docks beside **Model**, but it takes the front and covers the Model browser. The host has no call that brings **Model** to the front.
- The context menu of the part in the Model browser (kind `document`) draws the row **Open Flow workbench**, and the row works.
- The layout of the active environment docks the pane at the left and the inspector at the right.

## Considered Options

- **Only the ribbon:** Rejected. The window does not draw it, so no person could open the workbench.
- **A browser pane at the start:** Rejected. This was our first decision, and the first two measurements show that it breaks the rule of the cold start.
- **The command search of the window:** Rejected. It does not find the commands of add-ins today, although the method `ui.search` does.
- **A window that is always open:** Rejected. The Design System does not permit a window at a cold start.

## Consequences

- The entry is less visible until the host draws the ribbon: a user must know the context menu of the part. The user manual must name it.
- The start registers the commands, the environment, and the menu row. It makes no pane and no window.
- **Flow.Open** needs a part in front. Without one, it makes nothing and the status bar shows "Open a part to use Flow."
- **Flow.Open** makes the pane and the inspector, and then activates the environment. While the workbench is open, **Flow.Open** shows each closed surface again: the window has a control to close the inspector, and **Finish Flow** is on it.
- **Flow.Finish** is in the header of the inspector. It leaves the environment and removes the pane, the inspector, and the result from the view.
- Each button starts a command with a registered ID. When the host draws the ribbon, the same commands appear there without a change of the add-in. The commands that repair a state of a panel are for its buttons only (`PlacementPanelAction`).
- A command cannot be removed from the host. The add-in reads `commands.list` first and registers only the missing commands.
- A disabled command still sends `command.started`. Each handler thus checks the state of the study itself.
