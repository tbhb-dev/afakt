---
type: Architecture
title: Faults of the read workflow
description: What a pause, a stop, or a failure does to the read workflow, and its faults with their scores.
x-afakt-id: 01mb12wmp0exk9zhah8gf038fz
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Faults, order: 9}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/work-service/text-from-strangers.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the read workflow

This page says what stops the [read workflow](index.md) and what can go wrong in it.

## Pause, stop, and failure

It goes on during a pause and in safe mode, as [the common rules](../common-rules.md#pauses-stops-and-cancellation) say. If the workflow fails, the next wake starts it again. The list then has every entry whose record isn't stored yet, and a second read of the same record doesn't change anything.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A stranger's text gets to an agent | The agent follows somebody else's orders | The [requirement for such text](../../../../../../../../requirements/server/work-service/text-from-strangers.yaml), with its tests | Hold it back until a person has accepted that version | 4 × 2 = 8, critical |
| A verdict counts for an account that may not judge | Code merges without a real approval | The account behind each verdict, by its number | Show it, and don't count it | 3 × 2 = 6, critical |
| A read is older than what afakt has stored already | A new head disappears, or a merged pull is open again | The forge's time of change, in both versions | Keep the newer one, and read again | 3 × 1 = 3 |
| Read doesn't notice that a merged pull belongs to an attempt | A second change is about the same step, and waits for the target that the attempt has | A look for an attempt whose record has the pull's repository and source branch | Leave out the change if there's an attempt | 2 × 1 = 2 |
| Strangers use up the share with comments | Changes to pulls arrive only with the comparison | The entries that wait for the share | None. The comparison adds them without the share | 1 × 2 = 2 |
| GitHub sends something that the adapter can't read | One record stays out of date | An error with the field's name, and without its value | Set the entry aside, and report it | 2 × 2 = 4 |
