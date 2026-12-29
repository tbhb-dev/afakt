---
type: RFC Page
title: Order of work and alternatives
description: The steps with their tests, the texts and requirements that change, and the options set aside.
x-afakt-id: 01mazgtpp8fvavzm8432dba79y
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T23:47:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T23:47:33Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, agents, server]
sidebar: {label: Order of work, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Order of work and alternatives

## Steps

| Step | Contents | Needs |
| --- | --- | --- |
| 1. Reports | A new table for workers. A worker reports on `link.sock`, and the server keeps the list. `afakt worker list` shows it. The server opens the socket on Linux too, and without the LLM gateway | Nothing |
| 2. Placement | A Temporal worker in the server, with the dispatcher. The waiting list, the scheduler, the reservations, and the claim. The API gets the needs and loses the field `worker` | 1, and a Temporal history that survives a restart of the server. Today, the built-in Temporal keeps it in memory |
| 3. Launches from workflows | `ExecuteAgentLaunch`, and a first workflow that uses it for a build and a review of the result | 2 |
| 4. Free memory | Workers also report the memory and disk space that are free, and the scheduler compares with that | A trial of how to measure it on macOS, Linux, and Windows |
| 5. More than one workload on a worker | The limit of one goes, and reservations alone decide | 4 |

Nobody names a worker anymore after step 2, and that doesn't have to wait for the trial.

**Only step 4 completes an approved requirement.** [`worker-that-fits`](../../../../../requirements/server/worker-that-fits.yaml) also covers a worker whose memory or disk is full because of other programs. After step 2, the scheduler knows only what workloads have reserved.

Preferences, closeness to a cached image, and quotas come when somebody needs them.

## Tests

- **The scheduler is a function** from the list, the workers, and the reservations to new reservations. Tests with random input check that it never reserves more than a worker offers, that every need matches, and that a workload that could start isn't left behind.
- **A busy worker beside a free one:** the next launch starts on the free one.
- **One Mac and one Linux computer:** a launch that needs macOS waits for the Mac. A launch that runs anywhere goes to the Linux computer meanwhile.
- **A worker stops between the reservation and the claim:** the launch runs once, on another worker. After its return, the first worker boots nothing.
- **A report between the claim and the boot:** the reservation is still there afterwards.
- **A second scheduler on the same database:** the same room never goes to two workloads.
- **A restart of the worker** at each point between the claim and the end: it never has two workloads in one place, and no room stays reserved for a workload that's gone.
- **A restart of the server** while launches wait: they start in the same order as without it.
- **A restart of the server** during a call of `ExecuteAgentLaunch`: the agent runs once, and the workflow gets its result.
- **A cancelled workflow:** its launch leaves the list, or its workload stops, before the workflow ends.

## What changes in approved texts

Before step 1, the content of this proposal moves to a page of its own in the [workload architecture](../../engineering/architecture/workloads/index.md), `scheduling.md`. [Launches from workflows](launches.md) moves to [agent execution](../../engineering/architecture/agents/execution.md) instead, because the workloads layer doesn't know agents. The same pull request changes these texts and archives the proposal:

| Text | Today | Proposed |
| --- | --- | --- |
| [`no-worker-fits`](../../../../../requirements/server/no-worker-fits.yaml), its check `never-enough-memory` | A worker with 32 GB can take a launch that needs 32 GB | The check compares with what the worker offers, which is less than its memory |
| The requirements that speak of a slot: [`worker-that-fits`](../../../../../requirements/server/worker-that-fits.yaml), [`launch-order`](../../../../../requirements/server/launch-order.yaml), [`waiting-launch`](../../../../../requirements/server/waiting-launch.yaml), [`change-launch-priority`](../../../../../requirements/server/change-launch-priority.yaml), [`drop-waiting-launch`](../../../../../requirements/server/drop-waiting-launch.yaml), [`spare-the-only-mac`](../../../../../requirements/server/spare-the-only-mac.yaml), and [`nothing-starts`](../../../../../requirements/server/nothing-starts.yaml) | A free slot | Room for the launch, because a slot has no size |
| [Placement](../../terms/placement.md) and [agent dispatcher](../../terms/agent-dispatcher.md) | The dispatcher picks the worker | The scheduler picks it, for every workload |
| [Agent launch slot](../../terms/agent-launch-slot.md) | A launch gets a slot first and then a worker | The term goes. A reservation already includes its worker |
| [Agent execution](../../engineering/architecture/agents/execution.md#launches-in-the-servers-database), step 2, and the [runtime view](../../engineering/architecture/06-runtime-view.md) | The same order | The dispatcher waits for the scheduler |
| [Agent execution](../../engineering/architecture/agents/execution.md#workers-on-linux), workers on Linux | The launcher runs on the server's queue, and the worker gets only workload operations | The launcher runs on the worker. Only the workflows around it run in the server |
| [Workload lifecycle](../../engineering/architecture/workloads/lifecycle.md) | Begins with `provisioning`. `create` prints the ID when a worker has the workload. The warm pool counts against what a worker can run | Begins with `waiting`, and `create` prints the ID at once. The worker gives up machines of the pool when a workload needs their memory |
| `--worker` in [agent execution](../../engineering/architecture/agents/execution.md) and [`agent-request-check`](../../../../../requirements/command-line-tool/agent-commands/agent-request-check.yaml) | A required option of `afakt agent exec` | The options for the needs |

## Differences from earlier drafts

| Earlier | Here | Why |
| --- | --- | --- |
| Task queues for each capability, which every matching worker polls | One task queue for each worker | Temporal gives a task to whichever worker asks first. It can't compare workers, keep the only Mac free, or refuse what fits nowhere |
| Dispatchers request a place, and repeat that later | One list with one order | Otherwise, the first dispatcher after a worker becomes free gets it, even if an older one waits |
| The worker changes its number of slots with its load | Each workload reserves its own size | One slot can't stand for both 2 GB and 32 GB |
| A workload without a reservation can still take a slot | Only the scheduler reserves | It would jump the queue |

## Alternatives

| Option | Why not |
| --- | --- |
| The scheduler as one endless workflow | It would need the whole list and all reports in its history, and has to start over whenever that gets too long. The database already has them |
| The resource-based worker tuning of Temporal | A worker stops asking for work when its own computer is full. That protects a computer, but it doesn't choose one |
| Priorities in a Temporal task queue | They order the tasks of one queue, but this order has to cover all workers |
| Kubernetes itself | Its nodes run on Linux and Windows, not on macOS, and workers stay [outside a cluster](../0004-server-on-kubernetes/workers.md) |
| Building the worker link first | It needs certificates and a network port. Placement can start on the connection that exists |

## What comes from Kubernetes, and what doesn't

The cycle of filter, rank, and reserve is the one of the [Kubernetes scheduler](https://kubernetes.io/docs/concepts/scheduling-eviction/scheduling-framework/), and so is counting the size in each request. afakt departs from it on purpose here:

- **afakt refuses what no worker could ever run.** In Kubernetes, such a pod waits.
- **afakt never stops a workload to make room,** because the agent would lose its work.
- **afakt never starts a second copy because a worker is silent.** The first may still be working.
