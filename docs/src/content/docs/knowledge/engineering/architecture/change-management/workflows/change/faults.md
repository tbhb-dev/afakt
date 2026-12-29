---
type: Architecture
title: Faults of the change workflow
description: What a pause, a stop, or a failure does to a change, and the faults of the change workflow with their scores.
x-afakt-id: 01mb12wmkvener9sm3sx8w7ng1
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the change workflow

This page says what stops the [change workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

The [common rules](../common-rules.md#pauses-stops-and-cancellation) apply to both workflows. For this one:

- **During a pause,** a launch that runs already can finish, and the workflow stores its version. The next review starts after the pause.
- **After a stop of the attempt,** there's a pause on the change. If a step had begun, the attempt is `halfway` in most cases, and keeps its targets. Until this change goes on, only [the exceptions](../targets.md#who-has-a-target) can work there. After the pause, `preparing` begins with a look at the targets.
- **After a failure,** the next run reads the records. If an attempt is `running`, it waits for that one, and starts the attempt workflow again if it's missing. Otherwise, it begins as at the start. A verdict or a yes that still counts takes it straight through `checking`.

## Faults

The [common faults](../../../work-management/workflows/faults.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| Steps run with a permission for another version | Something happens that nobody allowed | `StartAttempt` compares the versions in its transaction | Don't start, and go back to `checking` | 3 × 2 = 6, critical |
| An operation has the wrong facts in the integration's list | A step that's up to the operator runs without them | The reviewer sees the row that counts. For a routine procedure, nobody does | Correct the list, and take the permission away from each procedure with that operation | 4 × 2 = 8, critical |
| Somebody alters a target by hand between the read and the first step | The steps start from something else than the reviewer saw | The check of the first step, or the integration's next comparison | Go back, and write a new version | 3 × 2 = 6, critical |
| A stranger's text gets an agent to write a harmful change | Somebody approves it, and it alters a target for the stranger | The change shows its author and the launch with its inputs, also to the reviewer | A reviewer looks before the start, even at a change that's routine or has disposable targets. The operator decides about reserved steps. Drop the change, and pause the work behind that launch | 4 × 2 = 8, critical |
| An agent writes one change after another | Reviews and questions pile up, and other work waits | The number of open changes from one launch | Pause the work behind that launch, and drop its changes | 2 × 2 = 4 |
| The integration takes the pull of an attempt for a separate one | A second change applies the same commit again, and waits for a target that the attempt has | The comparison of open changes with the pulls of attempts | Drop the second change. `OpenPull` writes the link before it calls the forge, so that this can't happen | 2 × 1 = 2 |
| A person's observation is wrong | The steps start from something else than the version says | The observation after the step | Go back, or end as `halfway`. The result says that a person saw it | 3 × 2 = 6, critical |
| The integration can't read a target | The change waits, although everything else is there | The failed `ReadTargets` | Wait, and tell somebody after an hour. An error is never “unchanged” | 2 × 2 = 4 |
| The server ends after `StartAttempt`, and before the attempt workflow begins | The attempt has the targets, but nothing happens there | The next wake finds an attempt without a workflow | Start the workflow for that attempt | 1 × 2 = 2 |
| An old change keeps its turn, and never starts | Newer ones at the same target wait behind it | The wait for a target is past its limit | None by itself, because only a change that waits for nothing else keeps its turn. Tell somebody | 2 × 2 = 4 |
