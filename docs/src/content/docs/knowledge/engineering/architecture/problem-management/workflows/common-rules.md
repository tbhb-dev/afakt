---
type: Architecture
title: Common rules of the problem management workflows
description: How the problem workflow wakes, the limits for agents that nobody asked for, pauses, stops, and time limits.
x-afakt-id: 01mb12wmttfwx91qkgyw2qjhyn
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:00Z"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Common rules, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Common rules of the problem management workflows

This page has the rules that the [workflows of problem management](index.md) share.

## How they work

The [rules of work management](../../work-management/workflows/common-rules.md#how-they-work) apply here too. The records decide, and the only signal is `wake`. Every five minutes, the look at everything open sends it as well. That also starts a missing workflow. The problem workflow runs on the Temporal worker in the server.

- **A state on these pages is a step of the workflow.** The record of a problem keeps only [its four states](../problems.md#states).
- **Each run changes only its own problem,** with two exceptions. The cases of a [duplicate](problem/investigation.md#duplicates) move to the older problem in one transaction. `AddCase` does the same with a case that doesn't fit.

### Agents

A workflow never creates a launch. It uses the [calls for agents](../../work-management/workflows/agents.md#agents-and-their-launches), and writes the agent's ID to its record between `CreateAgent` and `Wait`.

| Work | Subject | Agent |
| --- | --- | --- |
| `investigate` | The problem | A new one for each investigation. After a refused version, the one that wrote it |
| `Review` | The review | [For each review a new one](../../work-management/workflows/review/reviewers.md#who-may-review). It never took part in the investigation, and never wrote the proposal |
| `Verify` | The explanation | A new one. It had no part in the investigation, its reviews, or the fixes |

**In the first build, an agent has one launch,** and its answer is the result. That's enough for all three. Until `Send` exists, a new agent corrects a refused version, with all the records.

**The next investigation gets a new agent** because the last one would defend its own explanation. The records tell the new one what the last one ruled out.

## Agents that nobody asked for

Nobody asks for an investigation, so it needs limits. The operator sets these limits for each project. Their first values are guesses:

| What | First value | At the limit |
| --- | --- | --- |
| Agents that the problem workflows of a project have at work, for all three kinds | 1 | The others wait for [the turn](problem/investigation.md#the-turn) |
| Launches for `investigate` about one problem, since the operator's last answer about it | 3 | The next one needs [an answer from the operator](problem/investigation.md#the-third-investigation) |
| Open work items of a project that remove causes, and that a problem workflow wrote | 5 | The next fix waits for [room](problem/fixes.md#from-the-explanation-to-the-fixes) |
| Everything else that an explanation leads to | The [limits for improvements](../../work-management/origins.md#limits-for-improvements) | The same as for a loop |

- **A program opens problems and counts cases,** and a program runs the watch. To count a hundred failures in one night then costs no launches.
- **A fix has agents of its own,** which its work item workflow starts. The third limit is there for them.
- **A person can go past the third limit** and let a fix start at once, because that's a request. Nobody can go past the first one, but a problem that a person asks about comes first.

## Pauses, stops, and cancellation

| What happens | What the problem workflow does |
| --- | --- |
| Somebody [pauses](../../work-management/waiting.md#pauses) the problem | It starts nothing new. What runs can finish, and then the turn goes to another problem. Cases, verdicts, and answers still arrive. The problem can't end before the pause does |
| Somebody cancels the task, or interrupts the conversation, of one of its agents | The problem gets a pause in the name of whoever did that. The launch that ends with it doesn't count as an investigation |
| The operator stops everything, or safe mode begins | In the first case, its agents stop. It starts nothing until the operator has ended safe mode |
| Somebody drops the problem | It cancels its review and its agent, waits until both have stopped, and ends |
| Somebody cancels the workflow itself | The next wake starts it again |
| The workflow fails | Its agent finishes. The next wake starts the workflow again, and it takes the state that follows from the records |

**A pause of a problem doesn't cover its fixes** (proposed). They're work items of their own, and an item can also have another origin. Whoever wants to hold back a fix pauses that item.

## Time limits

The [limits of work management](../../work-management/workflows/common-rules.md#time-limits) apply here too, for example to launches. These are new, and first guesses:

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| An activity that only waits, for example for an agent | 5 minutes, with a heartbeat every 30 seconds | No limit on its tries. The launch that it waits for has one |
| One count of the watch | 1 minute | 10 minutes. The next count is a day later anyway |
