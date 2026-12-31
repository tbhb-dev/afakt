---
type: RFC
title: Parts for workflow graphs
description: Which parts the design system takes from a workflow editor and run viewer, and how a node and a route show their state.
x-afakt-id: 01mb5g6h7qef8v1pe776xzkky1
x-afakt-label: RFC-0024
x-afakt-rfc-status: approved
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T12:00:00Z"
tags: [web-ui, design-system]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Parts for workflow graphs

## Summary

The design system gets the parts for a graph of a workflow: first those that show a run, then those that edit a definition. Read-only maps and metros stay on the Eclipse Layout Kernel (ELK) with the design system's own shapes, and React Flow is for the workflow canvas. A node and a route say their state in words and line weight, and selection never hides it. The [mockups](mockups.mdx) show some of these parts.

## Problem

The Studio, a spike of a workflow editor and run viewer in [tbhb-dev/temporal-interpreter](https://github.com/tbhb-dev/temporal-interpreter), draws runs that the design system has no parts for. A copy of its screen would show state by hue, with red and amber where there's no alarm. Its selection also covers what happened. Some parts of the design system with a fitting name only play a fixed demo.

## Proposal

The design system takes parts, not the Studio's screen, interpreter, or graph format, and this proposal doesn't add a screen. A screen that uses these parts needs its experience page and its own proposal first.

The verdict in each table is one of three. _Exists_ is a part that's ready to use. A part to _extend_ lacks some behavior. _New_ means that there's nothing to build on.

### First set: a read-only view of a run

| Part | Verdict | What it does |
| --- | --- | --- |
| State words | extend `StateChip` | Adds Running, Skipped, and a wait for a timer or event. Failed uses `Watch`, Completed and Canceled use `Ended`, and a wait for a person uses `Decision`, each with its own word |
| Connection state | extend `QualityMark` | Whether the view is live |
| Node | new | Kind glyph and word, ID, state, visit, and one optional line about the step |
| Rows of a node | extend `Disclosure` | A step's body opens inside its node |
| Decision rows | new | One row for each route that shows its condition and its target |
| Route, label, and loop back | extend `LineOverview` | The same line grammar on a React Flow edge. It adds a return path and the selection rails |
| Canvas | new | Pan, zoom, fit, and follow, without movement when a person asks for reduced motion |
| Canvas controls | new | Zoom in, zoom out, and fit |
| Layout | new | ELK places the graph. The view says when it's arranging. A person can still read it when layout fails |
| Run as an ordered list and table | new | The same facts without the canvas. A phone shows this in its place |
| Switch between canvas and list | extend `ToggleGroup` | One view at a time |
| Inspector | extend `SidePanel` | Details of the selected step |
| Decision trace | new | Why each route matched or didn't |
| Values read | extend `StructuredList` | Each value with a link to the step that made it |
| Raw input and output | exists: `CodeBlock` | |
| Visits of a step | new | Previous, next, latest, and a list, while live, paused, or disconnected |
| Waiting for a timer or event | extend `Countdown` | What the step waits for, and its deadline |
| Workspace | extend `AppShell` | Graph and inspector, with a row for each run in the left panel |

No frame shows a node's body that opens, the canvas controls, the layout while it arranges, the run as a table, the switch between canvas and list, or the left panel of the workspace. Of the visits of a step, a frame shows only the list. The canvas in the frames scrolls, but doesn't zoom, fit, or follow.

### Second set: editing

| Part | Verdict | What it does |
| --- | --- | --- |
| Handles and connections | new | Connect and reconnect, also without dragging |
| Preview of a changed wire | new | Shows the wire before it applies |
| Step palette and insert on a wire | new | Add a step |
| Node inspector | extend `SidePanel` | Loop exits, ports, and raw definition |
| Route inspector | extend `RadioGroup` and `Select` | Match mode, order, rule, and destination |
| Condition builder | new | Nested `all`, `any`, and `not` groups, and expressions |
| Value picker | new | Choose a value from earlier steps |
| Change preview | extend `ActionNeeded` | Apply or dismiss a change, and see what a delete removes |
| Problem list | extend `PageHeader` | What's invalid, and where |
| Undo, saving, and conflicts | new pattern | Undo and redo, saved, offline, and conflict |
| Check, save, and run | exists: `Button` | |
| Toolbar | extend `Toolbar` | Takes any controls |
| Definition as an ordered list | new | The same steps and routes without the canvas. A phone edits from it |

Of this set, the frames show only a new target for a route, with its preview, the buttons to apply or dismiss it, and the definition as a list.

Later: code editor, child runs, playback, breakpoints, comparing paths, verdicts, expression results, event history, actions on a run, questions, reviews and votes, agent output, grouping, banners, and breadcrumbs.

## On a phone

A phone doesn't show the canvas. For a run, it shows the steps as an ordered list, with each step's state and the routes of a decision. For editing, it shows the definition as the same kind of list, without the state of a run.

Each step row and each route row under a decision is a selectable button. A person taps a step or route, or activates it with Enter or Space on a keyboard, to select it. The chosen row shows `✓ Selected`, and its inspector or route editor opens above the list. In editing, choosing a route opens the route editor above the list, where a person picks a new target from a list box and previews the change in words before applying or dismissing it. Moving back down the list lets a person select another step or route. The inspector or the change comes before the list on the screen and in keyboard order.

## State of a node and a route

The base of these rules is the [route grammar of Line overview](../../design/components/time-and-workflows/line-overview/index.mdx#route-grammar). On every view of a run, a heavy line means a route that the run took, a thin line is a possible one, dashes mark what's unconfirmed, and `↩` marks a return. A map with no run keeps line width for route role, as [Flow charts](../../design/data/visualization/flow-charts.mdx) states.

- **Color doesn't show the kind.** Nodes of all kinds share one background and outline. A node shows its kind as a glyph beside a word, and the glyph can't replace the word.
- **Selection is a layer of its own.** A selected route gets a rail on each side of its line, with canvas between, and the line itself keeps the weight and contrast that tell a reader whether the run took it. On a node, selection is an inside outline. Both get a check and the word Selected.
- **Red and amber stay with alarms.** Healthy and finished work is gray. A failed step shows a strong neutral outline, a mark, and a word, with red only when an alarm exists, as [Color](../../design/foundations/color.mdx#who-needs-to-act) states. [States and levels](../../design/patterns/states-and-levels.mdx) gives the same rule, and `LineOverview`, which draws a fault in red, follows it.
- **Actions that destroy select first, then act.** Deleting a step or route follows [Select before operate](../../design/components/actions/select-before-operate/index.mdx) and [Labels and actions](../../design/content/labels-and-actions.mdx#destructive-actions): a person selects and arms the action first, then confirms with a neutral armed control and a hazard mark rather than red.

| State | Line | Mark and word on the node or row |
| --- | --- | --- |
| Possible | Thin, muted | Possible |
| Taken on any visit | Heavy, still | Taken |
| Not taken | Thin, muted | Not taken, and the reason |
| Not evaluated | Thin, muted | Not evaluated |
| Skipped step | As its routes | Skipped, in muted text |
| Loop back | Its own return path | `↩` and the visit |
| Running | Unchanged | `● Running` and the time it has taken, or the branch count on a parallel step |
| Waiting for a timer or event | Unchanged | Waiting, for what, and until when |
| Waiting for a person | Unchanged | The decision chip with the choice in it |
| Failed | Unchanged | Strong outline, `! Failed`, and an alarm badge only if an alarm exists |
| Unknown | Dashed | `? Unknown` |
| Completed or canceled | By route | `✓` and the word |

A dash never means skipped, because dashes already mark what's off, unconfirmed, or old.

New color tokens only alias semantic roles that exist, so the graph doesn't need a new hue.

| New token | Alias |
| --- | --- |
| `graph.canvas.bg` | `color.surface.canvas` |
| `graph.node.bg` and `.bg-hover` | `color.surface.level-1` and `.level-1-hover` |
| `graph.node.border` | `color.border.control` |
| `graph.node.selected.border` | `color.border.selection-mark` |
| `graph.node.failed.border` | `color.border.emphasis` |
| `graph.edge.possible` and `.taken` | `color.fg.muted` and `color.fg.default` |
| `graph.edge.selected.casing` | `color.border.selected` |
| `graph.handle.bg` and `.border` | `color.surface.canvas` and `color.border.control` |
| `graph.connection.preview` | `color.border.focus` |
| `graph.breakpoint` | `color.fg.default` |

`color.fg.muted` and `color.fg.default` resolve to the same color, and so do `color.border.selected` and `color.border.focus`. Weight, rails, and dashes tell those states apart, not color.

Sizes need tokens too. They cover nodes, rows, gaps, handles, zoom limits, and panel minimums.

## Canvas library

Read-only maps and metros stay on ELK with the design system's own shapes. [React Flow](https://reactflow.dev) is for the workflow canvas, where a person draws, runs, and debugs a graph. It gives pan, zoom, and fit, and takes the design system's components as nodes and routes. Its [keyboard support](https://reactflow.dev/learn/advanced-use/accessibility) covers focus, selection, and movement.

### Other libraries tried

A comparison tried other mature libraries on the same graph, and React Flow stays:

- **Konva and PixiJS** draw pixels. Keyboard and screen reader support, tests that find a step, pan, zoom, and connection points would all fall to the design system to build.
- **AntV X6** is the closest. It has undo and selection built in, at the cost of a larger download.
- **JointJS** includes pan and zoom, undo, and selection only with its paid edition.

### Parts built on React Flow

React Flow doesn't give these. The design system builds them itself:

- **Layout.** The graph uses ELK, one of the libraries that [React Flow names](https://reactflow.dev/learn/layouting/layouting).
- **Undo.** Its example is under a paid license.
- **Connecting and reconnecting by keyboard.** Its handles answer a pointer or a tap.
- **A pinch that starts on a step.** Pinch zoom that starts over a step needs handling of its own.
- **A color for its credit link that has enough contrast.** The canvas keeps React Flow's credit link and styles it with a token that meets contrast in light and dark.
- **Reduced motion for animated edges.** A taken route doesn't animate.

The canvas takes its color mode from the design system's theme. By itself, React Flow doesn't read the theme that a reader chose on these pages.

At ordinary sizes, steps outside the view stay in the page, because taking them out removes them from the keyboard and screen reader. A larger graph uses the ordered list, and gets search later.

Before anyone builds the second set, a trial of editing has to show these:

1. A person connects and reconnects with the keyboard alone, and hears the result.
2. Selection and viewport stay after a new layout.
3. Undo brings back the graph, the selection, and the viewport.
4. The size of graph that stays quick to use while every step remains in the page.

## Requirements for each part

Before a build, each part has to work from the keyboard with a visible focus. It also needs a name for a screen reader, and enough contrast in light and dark. Its stories run in Storybook with the accessibility check, and its component page has an Accessibility tab.

## Decisions

| Choice | Decision and reason |
| --- | --- |
| Two-set order and parts in each set | The read-only run view gets built first and editing second, with the parts listed under each set, because viewing a run delivers value first and leaves time for the keyboard editing trial |
| React Flow's credit link on the canvas | The canvas keeps the credit link and styles it with a contrast-checked token, because React Flow has the MIT license and its makers [ask those who remove the link to subscribe](https://reactflow.dev/learn/troubleshooting/remove-attribution) |
| Selecting a step or route on a phone | Each step and route row is a selectable button that opens its inspector or route editor above the list, because a phone has no room beside the list and placing the panel first keeps the details in view and first in keyboard order |
| Graphs that outgrow the canvas | The ordered list serves them now, and search comes later, because keeping every step in the page preserves keyboard and screen reader access at ordinary sizes without adding search to the first set |

## Parts that the design system lacks

The mockups draw plain stand-ins for these, and the design system gets them before a build:

- A canvas with wires, arrowheads, and a key. The line weights come from `LineOverview`.
- A node, its kind glyph, and decision rows.
- Selection rails, and the preview of a changed wire.
- A run or a definition as an ordered list.
- A list of visits, and a change preview with two actions.
- A graph with its inspector beside it, or below it in a narrow window. On a phone, the inspector comes before the list.

The proposal for the [server screen](../0013-server-screen/index.md#parts-that-the-design-system-lacks) already lists a box for a fault and a group of old results, and this proposal uses those without a second version.

These parts share a name with what a graph needs, but only play a fixed demo: `Toolbar`, `AlertDialog`, `ApprovalRequest`, `EvidenceCard`, `Form`, and `Toast`. `Popover`, `DropdownMenu`, and `ContextMenu` take their content from the caller, but write the text of their own button. `Slider` takes its values from the caller, but names its thumbs itself. `Tabs` doesn't take a value from its caller, `Combobox` is a plain input with suggestions, and `FileTree` takes only file paths. The command palette and the go or no-go poll are drafts that the package doesn't export.

`LineOverview` shows a selected stop as Selected in place of its state, and a segment takes one state. Its line grammar moves to the graph with selection as a second value.

Read-only code views stay with `CodeBlock` and Shiki. For editing the raw text of a definition, CodeMirror 6 provides syntax-highlighted editing with keyboard support, so the design system doesn't build an editor on top of its read-only code viewer.
