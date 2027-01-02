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
| `Wait` | Waits until the agent has done its current work, and returns the result. For a conversation, that's the end of the turn, and its launch can go on |
| `Send` | Gives the same agent more work, as a message to its conversation. It returns the result at the end of that turn. The message makes a new launch only if [none is open that can take it](../../agents/execution.md#more-work-for-an-agent) |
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
2. Its next work needs different work grants or another agent profile. Work management gives that work to a new agent. A conversation can still gain rights through an [authorized, recorded change of its profile](../../agents/tasks-and-conversations.md#changes-of-a-conversations-profile). A task's agent can't gain rights, and workflows don't make such a change.
3. Somebody has deleted the maker.
4. Its last two reviews have both asked for changes.

After a third refusal, there's a question, whoever the maker is. Each new maker gets the records, with all findings and answers, but not the conversation of the earlier one. It uses the same provider if that one is free, because each further provider that helps [can't review the pull](../../agents/identity.md#providers).

**`Write` and `Plan` go back to the same agent after a refusal.** Only the second and third case lead to a new one there.

**A reviewer gets `Send` only to complete its own verdict,** when that's missing or invalid. The next review goes to a new agent, which finds all earlier findings in the records and doesn't need the old conversation. Besides, the agent of an outdated review may still be at work, and couldn't take a second launch. For `Verify` and `Validate`, the agent completes a missing result in the same way.

### What carries over

[The continuation policy](../../agents/tasks-and-conversations.md#continuation-policy) says what a new launch gets of the ones before it. The workspace stays at every level.

**Each `Send` on these pages goes on with the agent's conversation.** The maker then knows what it tried, and a reviewer doesn't have to read everything again for one missing line.

**Files of an earlier turn stay in the output folder,** so a draft there can look like a new one. To tell that a turn did something, a workflow relies on [`results.json`](../../workloads/input-output.md#output), checked against a `resultsSchema`.

### After a failed launch

afakt doesn't try again by itself. The workflow does, with `Send`, or with a new agent in the cases of [the list](#who-gets-the-work). Before that, [`MayStart`](common-rules.md#before-each-launch) counts the failures.

**Sometimes a worker stops reporting** while an agent works there:

1. The call keeps waiting until the worker reports again. Only a person can end the launch before that. No second agent starts in the meantime.
2. Once the launch has ended as lost, the workflow gives the same agent the work again. Its conversation goes on.
3. That prompt says to check first what's already there: what somebody pushed, and what the agent has written or commented.

What a lost workload leaves behind isn't settled, and nobody has tested it. Without the conversation, the agent goes on from its workspace and the records.
