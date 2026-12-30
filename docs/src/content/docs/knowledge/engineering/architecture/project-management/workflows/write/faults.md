---
type: Architecture
title: Faults of the write workflow
description: What a pause, a stop, or a failure does to the write workflow, and its faults with their scores.
x-afakt-id: 01mb12wmprec3bjebrgdg326tz
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the write workflow

This page says what stops the [write workflow](index.md) and what can go wrong in it.

## Pause, stop, and failure

- **During a pause of an item or a pull,** it goes on. Texts and states aren't work.
- **After a stop of everything,** it finishes the call that's under way, and doesn't make another one, not even a second try. The other entries stay on the list until the operator ends safe mode, and then start with `Comparing`.
- **After a removal of the integration,** the issues and comments remain on the forge.
- **After a failure,** the next run finds the entry that was under way, and looks for its result first.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A text contains a secret | Everybody can read it on the forge | The check before each call | Keep the text back, and tell the operator the kind of secret | 4 × 2 = 8, critical |
| The server ends after the call, and before it has stored the link | The same issue would appear twice | afakt's ID in the issues and comments since the first try | Store the link, and don't create anything | 1 × 2 = 2 |
| Somebody edits the record between the look and the call | The forge no longer shows their edit | The history on the forge, which Read gets after the event | Treat the edit as a request, as if it had come later | 1 × 1 = 1 |
| A bot and afakt keep undoing each other's change | Calls and messages without an end | The third time in an hour | Stop, and ask the operator | 1 × 2 = 2 |
| After an outage, more waits than the forge accepts | Some changes arrive hours later | The age of the oldest entry | Write in the [order](sending.md#order-and-limits), and show the age | 1 × 2 = 2 |
