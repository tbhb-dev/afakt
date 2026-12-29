---
type: Architecture
title: Common faults of the project management workflows
description: The faults that can happen in each workflow between afakt and a forge, with their scores.
x-afakt-id: 01mb12wmvdec5s1qmvcdzvndtv
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Common faults, order: 12}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Common faults of the project management workflows

This page has the faults that can happen in each of the [workflows of project management](index.md).

## Common faults

Each of the workflows can have these, next to the [common faults](../../work-management/workflows/faults.md#common-faults) of work management. The scores mean the same as [there](../../work-management/faults.md#faults), and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The forge says that it doesn't know a record, although only the credentials can't see it | afakt takes a pull or an issue for deleted, and work stops or finishes without it | A second read, of the repository itself | Mark a record as gone only if the same credentials can read its repository | 3 × 2 = 6, critical |
| One entry fails each time | That record stays out of date | Its count of failures in a row, without those from an outage | Go on with the others after each one. After the third, show the entry with the integration, and try it again after the next event or comparison | 1 × 2 = 2 |
| A list grows faster than its workflow works | Changes arrive late on one side | The age of the oldest entry | Take the [important ones first](read/index.md#order-and-share), and show the age | 1 × 2 = 2 |
| The server ends between a change and its wake | The next step starts late | The wake every five minutes | None, because the entry is still there | 1 × 2 = 2 |
