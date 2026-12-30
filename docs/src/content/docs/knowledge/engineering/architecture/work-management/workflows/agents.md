---
type: Architecture
title: Agents in the work management workflows
description: How a workflow gives work to an agent, which agent gets it, what carries over, and what follows after a failed launch.
x-afakt-id: 01mb12wms0f1essdy0vqwtse99
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Agents, order: 12}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agents in the work management workflows

This page says how a workflow of [work management](index.md) gives work to agents.

## Agents and their launches

An [agent](../../../../terms/agent.md) lasts, and a launch is one run of it. A workflow creates an agent, or gives an existing one more work. It never creates a launch. afakt does that in both cases.

These are the calls from the [design of agents](../../agents/execution.md#agents-in-a-workflow). None of them has code yet:

| Call | What it does |
| --- | --- |
| `CreateAgent` | Creates an agent with its first launch, and returns the agent's ID without waiting for the launch. If afakt refuses to create the agent, it returns an error with the reason |
| `Wait` | Waits for the end of the agent's open launch, and returns its result |
| `Send` | Gives the same agent more work, which makes a new launch. It returns the result after the end of that launch |
| `ExecuteAgent` | `CreateAgent` and `Wait` in one call |

- **These workflows use `CreateAgent` and `Wait`, and not `ExecuteAgent`.** Between the two, an activity called `RecordAgent` writes the agent's ID to the record that the work belongs to. A build and its pull have separate workflows, and the later one finds the agent only there.
- **Whoever has the agent's ID can read its launches,** also while one of them runs. A record can then show a launch from its start.
- **An agent has at most one launch that hasn't ended.**
- **In the first build, an agent has one launch.** `Send` comes with [later launches](../../agents/spec/later-launches.md). Until then, a new agent gets the work each time, with all the records (proposed).
- **Prompts and results are references.** Their text never goes into the history of a workflow.

### Who gets the work

| Work | Agent |
| --- | --- |
| `Build`, `Fix`, `Research`, and the repair of a draft | The **maker**. An item has one for each target branch, and a pull keeps the one that built it. A person's request without a work item gets a new one, and its pull keeps that one too |
| `Write` | First a new one, and then always the same for this item or goal |
| `Plan` | First a new one, and then whichever wrote the last version of the plan |
| `Verify`, `Validate` | Each time a new one, which had no part in the work |
| `Review` | For each review a new one, and never a maker |

**The maker stays,** because it knows the code and why it's like that. A new one takes over in these cases:

1. Since the maker got its first work, the plan has changed.
2. Its next work needs other rights or another agent profile. An agent's rights [never widen](../../agents/identity.md).
3. Somebody has deleted the maker.
4. Its last two reviews have both asked for changes.

After a third refusal, there's a question, whoever the maker is. Each new maker gets the records, with all findings and answers, but not the conversation of the earlier one. It uses the same provider if that one is free, because each further provider that helps [can't review the pull](../../agents/identity.md#providers).

**`Write` and `Plan` go back to the same agent after a refusal.** Only the second and third case lead to a new one there.

**A reviewer gets `Send` only to complete its own verdict,** when that's missing or invalid. The next review goes to a new agent, which finds all earlier findings in the records and doesn't need the old conversation. Besides, the agent of an outdated review may still be at work, and couldn't take a second launch. For `Verify` and `Validate`, the agent completes a missing result in the same way.

### What carries over

Each launch after the first can choose a level with [`continuationPolicy`](../../agents/spec/later-launches.md#home-folder). Without a choice, the value from the agent's spec counts. The levels belong to the design of agents:

| Level | What the next launch finds |
| --- | --- |
| `none` | A new start from the spec |
| `memory` | The same, and what the harness noted for itself |
| `session` | The same as with `memory`, and the conversation |

Settings, hooks, and servers for the Model Context Protocol (MCP) always come from the spec. `/workspace` and `/output` stay at every level.

**Each `Send` on these pages uses `session`.** The maker then knows what it tried, and a reviewer doesn't have to read everything again for one missing line.

**A draft from an earlier launch can look like a new one,** because `/output` stays. For that reason, each prompt has the number of the attempt, and the agent writes it into its drafts. A draft with another number counts as missing.

### After a failed launch

afakt doesn't try again by itself. The workflow does, with `Send`, or with a new agent in the cases of [the list](#who-gets-the-work). Before that, [`MayStart`](common-rules.md#before-each-launch) counts the failures.

**Sometimes a worker stops reporting** while an agent works there:

1. The call keeps waiting until the worker reports again. Only a person can end the launch before that. No second agent starts in the meantime.
2. Once the launch has ended as lost, the workflow gives the same agent the work again, at the level `session`.
3. That prompt says to check first what's already there: what somebody pushed, and what the agent has written or commented.

What a lost workload leaves behind isn't settled, and nobody has tested it. Without the conversation, the agent goes on from its workspace and the records.
