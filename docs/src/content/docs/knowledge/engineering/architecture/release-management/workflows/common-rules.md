---
type: Architecture
title: Common rules of the release management workflows
description: How the workflows of release management wake and get agents their part, with pauses, stops, and time limits.
x-afakt-id: 01mb12wmvsfryrfjw7x2chjbje
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Common rules, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Common rules of the release management workflows

This page has the rules that the [workflows of release management](index.md) share.

## How they work

The [rules of work management](../../work-management/workflows/common-rules.md#how-they-work) apply here too. The records decide, the only signal is `wake`, and the look at everything open sends it as well. For releases, that look goes through all that aren't settled. The workflows run on the Temporal worker in the server.

What's new:

- **The release says what should be, and the publication says what's there.** The publication workflow compares the two, and makes one [attempt](../publishing.md#attempts) after the other until they agree. A withdrawal takes the same way as a release, with another goal.
- **A wake starts a missing release workflow, but not a missing publication workflow.** The release workflow gets that wake too, and starts its child again with the same ID.
- **The publication is a child of the release workflow,** and so is a review. If the release workflow fails, both go on.
- **No state outside the records.** A release can wait for days, and the server gets updates in that time. Everything that a new run needs is in the database, or at the destination.

## Agents

Only one kind of work needs an agent that these workflows start themselves. The review workflow chooses its own.

| Work | Subject | Agent |
| --- | --- | --- |
| `notes` | The release | First a new one, and then whichever wrote the last version |
| `Review` | The review | [For each review a new one](../../work-management/workflows/review/reviewers.md#who-may-review), and never one that wrote the notes |

- **A workflow never creates a launch.** It calls `CreateAgent`, writes the agent's ID to the release, and then calls `Wait`, as [work management](../../work-management/workflows/agents.md#agents-and-their-launches) does.
- **In the first build, an agent has one launch,** and its answer is the result. That's enough for both kinds. Until `Send` exists, each `notes` gets a new agent. That one finds the last version and all findings in the records.
- **[`MayStart`](../../work-management/workflows/common-rules.md#before-each-launch) comes before each launch,** and also before a review and a build.
- **No agent builds, signs, publishes, or withdraws anything itself.** It can only request a release or a withdrawal. Programs do the work, and no agent gets a credential for it.

## Pauses, stops, and cancellation

| What happens | Release workflow | Publication workflow |
| --- | --- | --- |
| Somebody pauses the releases of the product | It doesn't start a build, an agent, or a review. What runs already can finish, and its result counts after the pause | It begins [no further write](publication/conditions.md#before-each-write) for a release. A [withdrawal](publication/conditions.md#conditions-for-a-withdrawal) goes on, and a new one can start. A write that's under way finishes |
| The operator stops everything, or safe mode begins | The same. In the first case, its agents end too | It begins no further write, not even for a withdrawal. The only exception is a withdrawal that the operator asks for after that. A write that's under way finishes |
| Somebody cancels the task for `notes` or for the review, or interrupts the corresponding conversation | The releases of the product get a pause, in the name of whoever did that (proposed) | The same as in every pause of the product |
| Somebody drops the release | The work service refuses that if [a destination could have it](release/channels.md#drop-or-withdraw). Otherwise, the workflow cancels what runs, such as its build. Once that has stopped, it ends | It finds the release `dropped`, and ends as `skipped` |
| Somebody withdraws the release | It goes to `withdrawing` | It begins no other write for the release, and then [takes it out](publication/attempts.md#withdrawals) |
| Somebody cancels the workflow itself | It passes that on to its agent and its review. Its publications go on, and the next wake starts it again | It finishes the write that's under way, stores the result, and ends. The next wake starts it again |
| The workflow fails | The next wake starts it again. It finds its state in the records | The release workflow starts it again, and it [looks at the destination](publication/faults.md#after-a-failure-of-the-workflow) before anything else |

**A pause also works between two writes of a publication.** The attempt of a change goes on instead, because a stop in the middle could break its target. Here, that can't happen. A channel moves last, so people never find a release there with only some of its files. And whoever pauses the releases expects that nothing else goes out.

**A store could otherwise publish in the middle of a stop,** because its review takes days and ends on its own. For that reason, afakt keeps the [last step at a store](publication/attempts.md#stores) for itself.

## Time limits

The [limits of work management](../../work-management/workflows/common-rules.md#time-limits) also apply here. These are new, and first guesses:

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| A call to a destination or the build system | 30 seconds | 10 minutes |
| Sending the artifacts to one destination | 30 minutes, with a heartbeat | 1 hour |
| An activity that only waits, for example for an agent | 5 minutes, with a heartbeat every 30 seconds | No limit on its tries. The launch that it waits for has one |

After the last try at a destination, the workflow looks at what's there. If the write hasn't arrived, the attempt has `failed`, and [another one](publication/attempts.md#after-a-failed-attempt) follows later.
