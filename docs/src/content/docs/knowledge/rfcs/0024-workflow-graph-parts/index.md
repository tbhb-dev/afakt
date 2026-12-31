---
type: RFC
title: Parts for workflow graphs
description: Which parts the design system takes from a workflow editor and run viewer, and how a node and a route show their state.
x-afakt-id: 01mb5g6h7qef8v1pe776xzkky1
x-afakt-label: RFC-0024
x-afakt-rfc-status: draft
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

The design system gets the parts for a graph of a workflow: first those that show a run, then those that edit a definition. The canvas uses React Flow. A node and a route say their state in words and line weight, and selection never hides it. The [mockups](mockups.mdx) show the first parts.

## Problem

The Studio, a spike of a workflow editor and run viewer in [tbhb-dev/temporal-interpreter](https://github.com/tbhb-dev/temporal-interpreter), draws runs that the design system has no parts for. Copying its screen would bring state shown by hue, red and amber without an alarm, and selection that covers what happened. Some parts of the design system with a fitting name are fixed demos.

## Proposal

The design system takes parts, not the Studio's screen, interpreter, or graph format. This proposal adds no screen. A screen that uses these parts needs its experience page and its own proposal first.

In each table, "exists" means usable as it is, "extend" means that a part lacks some behavior, and "new" means that there's nothing to build on.

### First set: a read-only view of a run

| Part | Verdict | What it does |
| --- | --- | --- |
| State words | extend `StateChip` | Running, Waiting, Failed, Canceled, and Skipped |
| Connection state | extend `QualityMark` | Whether the view is live |
| Node | new | Kind glyph and word, ID, state, visit, and one optional line about the step |
| Rows of a node | extend `Disclosure` | A step's body opens inside its node |
| Decision rows | new | One row for each route, with its condition and target |
| Route, label, and loop back | extend `LineOverview` | The same line grammar on a React Flow edge, with a return path and the selection rails |
| Canvas | new | Pan, zoom, fit, and follow, without movement when a person asks for reduced motion |
| Canvas controls | new | Zoom in, zoom out, and fit |
| Layout | new | ELK places the graph. The view says when it's arranging, and stays readable when layout fails |
| Run as an ordered list and table | new | The same facts without the canvas. A phone shows this in its place |
| Switch between canvas and list | extend `ToggleGroup` | One view at a time |
| Inspector | extend `SidePanel` | Details of the selected step |
| Decision trace | new | Why each route matched or didn't |
| Values read | extend `StructuredList` | Each value with a link to the step that made it |
| Raw input and output | exists: `CodeBlock` | |
| Visits of a step | new | Previous, next, latest, and a list, while live, paused, or disconnected |
| Waiting for a timer or event | extend `Countdown` | What the step waits for, and its deadline |
| Workspace | extend `AppShell` | Graph and inspector, with a row for each run in the left panel |

### Second set: editing

| Part | Verdict | What it does |
| --- | --- | --- |
| Handles and connections | new | Connect and reconnect, also without dragging |
| Preview of a changed wire | new | Shows the wire before it applies |
| Step palette and insert on a wire | new | Add a step |
| Node inspector | extend `SidePanel` | Loop exits, ports, and raw definition |
| Route inspector | extend `RadioGroup` and `Select` | Match mode, order, rule, and destination |
| Condition builder | new | Nested "all", "any", "not", and expressions |
| Value picker | new | Choose a value from earlier steps |
| Change preview | extend `ActionNeeded` | Apply or dismiss a change, and see what a delete removes |
| Problem list | extend `PageHeader` | What's invalid, and where |
| Undo, saving, and conflicts | new pattern | Undo and redo, saved, offline, and conflict |
| Validate, save, and run | exists: `Button` | |
| Toolbar | extend `Toolbar` | Takes any controls |

Later: code editor, child runs, playback, breakpoints, comparing paths, verdicts, expression results, event history, actions on a run, questions, reviews and votes, agent output, grouping, banners, and breadcrumbs.

## How a node and a route show their state

The rules start from the [route grammar of Line overview](../../design/components/time-and-workflows/line-overview/index.mdx#route-grammar): heavy means taken, thin means possible, dashed means unconfirmed, and "↩" means return.

- **Kinds get no color.** Every node has the same surface and outline. A glyph of its own and the kind's word tell kinds apart, and the word always shows.
- **Selection is a layer of its own.** A route gets two rails beside its line, with canvas between, so the line keeps its weight and contrast. A node gets an inside outline. Both get a check and the word Selected.
- **Red and amber stay with alarms.** Healthy and finished work is gray.

| State | Line | Mark and word on the node or row |
| --- | --- | --- |
| Possible | Thin, muted | Possible |
| Taken on any visit | Heavy, still | Taken |
| Not taken | Thin, muted | Not taken, and the reason |
| Not evaluated | Thin, muted | Not evaluated |
| Skipped step | As its routes | Skipped, in muted text |
| Loop back | Its own return path | "↩" and the visit |
| Running | Unchanged | "● Running" and the time it has taken |
| Waiting for a timer or event | Unchanged | Waiting, for what, and until when |
| Waiting for a person | Unchanged | The decision chip, which names the choice |
| Failed | Unchanged | Strong outline, "! Failed", and an alarm badge only if an alarm exists |
| Unknown | Dashed | "? Unknown" |
| Completed or canceled | By route | "✓ Ended" with the word |

A dash never means skipped, because dashes already mark what's disabled, unconfirmed, or old.

New color tokens only alias semantic roles that exist. No new hue is needed.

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

Sizes need tokens too: nodes, rows, gaps, handles, zoom limits, and panel minimums.

## React Flow

[React Flow](https://reactflow.dev) gives pan, zoom, and fit, lets our own components be nodes and routes, and [lets the keyboard](https://reactflow.dev/learn/advanced-use/accessibility) reach, select, and move them.

It doesn't give these:

- **Layout.** We run ELK, which [it names among other libraries](https://reactflow.dev/learn/layouting/layouting).
- **Undo.** Its example is under a paid license, so we write our own.
- **A documented way to connect by keyboard.** Its handles answer a pointer or a touch.
- **Reduced motion for animated edges.** We don't animate a taken route.

We keep its attribution. We set its color mode from our theme, because on its own it doesn't read the choice that a reader made on our pages.

Before the second set gets built, a trial of editing has to show all of these:

1. A person connects and reconnects with the keyboard alone, and hears the result.
2. Selection and viewport stay after a new layout.
3. Undo brings back the graph, the selection, and the viewport.
4. The size of graph that stays quick to use, and whether drawing only what's in view breaks the keyboard or a screen reader.

## Before a part gets built

Each part works from the keyboard with a visible focus, has a name for a screen reader, and has enough contrast in light and dark. Its stories run in Storybook with the accessibility check. Its component page has an Accessibility tab.

## Decisions to make

| Question | Recommendation |
| --- | --- |
| Do read-only maps stay with our own shapes on ELK? | Yes. A map that nobody edits needs no handles. React Flow comes in for the workflow canvas, and stays open for a large dependency graph |
| Does line width mean "taken" where a run shows, and does [Flow charts](../../design/data/visualization/flow-charts.mdx) say so? | Yes. A map with no run may keep width for route role |
| Does a failed step show an outline, a mark, and a word, with red only when an alarm exists? | Yes. Line overview, which draws a fault in red, follows |

## Parts that the design system lacks

The mockups draw plain stand-ins for these, and the design system gets them before a build:

- A canvas with wires, arrowheads, and a key. The line weights come from `LineOverview`.
- A node, its kind glyph, and decision rows.
- Selection rails, and the preview of a changed wire.
- A run as an ordered list.
- A list of visits, and a change preview with two actions.
- A graph with its inspector beside it, or below it in a narrow window.

The [server screen](../0013-server-screen/index.md#parts-that-the-design-system-lacks) already names a box for a fault and a group of old results. This proposal uses those and adds no second version.

These parts share a name with what a graph needs, but are fixed demos: `Toolbar`, `AlertDialog`, `ApprovalRequest`, `EvidenceCard`, `Form`, `Slider`, `Toast`, `Popover`, `DropdownMenu`, `ContextMenu`, and `Countdown`. `Tabs` can't be controlled, `Combobox` is a plain input with suggestions, and `FileTree` takes only file paths. The command palette and the go or no-go poll are drafts that the package doesn't export.

`LineOverview` shows a selected stop as Selected in place of its state, and a segment takes one state. Its line grammar moves to the graph with selection as a second value.

For the text of a definition, the editor is CodeMirror 6, which our trial of code views recommends for editing.
