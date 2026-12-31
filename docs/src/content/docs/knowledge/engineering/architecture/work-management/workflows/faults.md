---
type: Architecture
title: Common faults of the workflows
description: The faults that can happen in any workflow, with their scores.
x-afakt-id: 01mb12wms5f6q8tpxpf5741eej
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Common faults, order: 13}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Common faults of the workflows

This page has the faults that can happen in each of the [workflows of work management](index.md), and in those of other areas.

## Common faults

The pages have the faults of each workflow. These can happen in any of the six. The scores mean the same as in [Faults and alarms](../faults.md#faults), and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A wake never arrives | The next step starts late | The look every five minutes finds a step that nobody took | That look sends another one | 1 × 3 = 3 |
| A workflow is gone, but its record is open | The work stands still | The same look | The wake starts it again | 1 × 2 = 2 |
| A workflow can't go on, because of a mistake in its code | The work stands still until somebody corrects the code | A detector for [stuck workflows](../../fdir/workflows.md#stuck-workflows) | Report it. Temporal tries again by itself | 2 × 2 = 4 |
| The server ends in the middle of an activity | The same step runs twice | Nothing, because it's harmless | Every activity first looks for what an earlier try has left | 1 × 3 = 3 |
| A read fails, and the code takes that for “nothing there” | Work starts twice, or an item finishes before its work is over | A test for each read | An error is never an empty answer. Without an answer, no move happens | 3 × 2 = 6, critical |
| A result arrives for a version that's no longer current | An old verdict or build could count | The versions in the result | Store it, and don't count it | 1 × 3 = 3 |
| A draft from an earlier turn remains in `/mnt/workload/output` if the workload has an output disk | An old text could count as the new result | The workflow requires fresh [`results.json`](../../workloads/input-output.md#output) for this turn, checked against `resultsSchema` | Earlier files can stay in the output image. Use the validated result for this turn, and check its attempt number if the workflow needs one | 2 × 2 = 4 |
| The agent is gone when it should get more work | `Send` has nobody to work | The answer to `Send` | Create a new agent, and give it the records | 1 × 2 = 2 |

**Some faults of the earlier design are gone.** Its workflows sent each other commands, and needed a list of unanswered ones, which could go out twice or not at all. Now they share a database, and a wake can come any number of times. Temporal keeps their timers through a restart, so a lost timer isn't on the list either.
