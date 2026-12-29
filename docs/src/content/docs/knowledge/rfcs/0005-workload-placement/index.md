---
type: RFC
title: Workload placement
description: Proposes that a request says what a workload needs, and that the server picks a worker for it, as Kubernetes does for pods.
x-afakt-id: 01mazgtpnkeavtr7vz9kkrb7vw
x-afakt-label: RFC-0005
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T23:47:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T23:47:33Z"
tags: [workloads, agents, server]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload placement

## Summary

1. **Nobody names a worker.** Instead, the workload's spec says what it needs: the labels of a worker, processors, and memory. That goes for every workload, whether an agent runs in it or not.
2. **A worker is an object like a Kubernetes node.** It reports what it has, and people give it labels or close it to new workloads.
3. **The server refuses a request that no registered worker could ever run.** That includes workers that are off at the moment. The error says what's missing.
4. **One scheduler in the server places everything else.** It goes through the waiting workloads by priority and age. Of the workers that fit, it picks the best one for each workload, and reserves room there.
5. **Temporal carries the work.** For each workload, a workflow in the server waits for the place: the workload dispatcher. Then it starts a second workflow on the task queue of the chosen worker.
6. **Agent launches depend on workloads, never the other way.** An agent dispatcher turns a launch into a workload spec and starts the workload dispatcher with it. The workloads layer has no field that says whether there's an agent.
7. **Workflows start agents in the same way as the API.** For a workflow, a launch is one call that returns the result.
8. **A started workload never moves,** and nothing stops it to make room for another.

**What `main` does today:** `POST /api/v1/agent-launch-requests` requires the field `worker`, and the launch goes to the task queue `agents/NAME`. If that worker is busy, the launch waits even when another one is free. This proposal removes the field.

## The parts

![A caller sends a request to the API server, which refuses it if no worker could ever run it. Otherwise it starts the workload dispatcher. For an agent launch, the agent dispatcher comes first and starts the workload dispatcher as a child. Another workflow can start the agent dispatcher too, and gets the result back. Next, the workload dispatcher adds the workload to the waiting list. Workers report what they have to the server. From the list and the reports, the scheduler writes a reservation. After that, the workload dispatcher starts the workload runner on the chosen worker's task queue. Before the worker boots the workload, it claims the reservation.](./placement.d2)

| Part | What it does | State |
| --- | --- | --- |
| List of workers | Keeps an object for each worker, with its labels, what it can offer, its conditions, and the time of its last report | New. An earlier table `workers` was unused, and a migration dropped it |
| Check of a request | Compares the needs with every registered worker | New |
| Waiting list and reservations | Say what waits, since when, and which worker has room reserved for what | New |
| Scheduler | Picks a worker for each waiting workload | New |
| Temporal worker in the server | Runs every workflow that doesn't have to be on a worker's computer, such as the two dispatchers | New |
| Workload dispatcher | Waits for the workload's place, and starts the workload runner there. At the end, it says how the workload ended | New |
| Workload runner | Boots the workload on the worker, and cleans up after its end | New. On `main`, `RunHarness` does this and also knows the harness |
| Agent dispatcher | Checks a launch, and makes a workload spec from it. From the workload's end and output, it makes the launch's result | Designed in [agent execution](../../engineering/architecture/agents/execution.md#launches-in-the-servers-database), not built |

The [agent launcher](../../terms/agent-launcher.md) goes. The workload runner and the agent dispatcher share its work.

**[Calls go down, and never up](../../engineering/architecture/agents/index.md#layers).** The agent dispatcher is the one part here that belongs to the agents layer. All others belong to the workloads layer, which doesn't import code for agents or have fields for them.

The workloads layer offers [every operation that a launcher needs](launchers.md), and agent launches use only those. For example, any caller can hold a waiting workload back and release it later, like a [scheduling gate](https://kubernetes.io/docs/concepts/scheduling-eviction/pod-scheduling-readiness/) of a pod. Kubernetes only allows new gates when somebody creates the pod, but a hold can also come while the workload waits. The agents layer does that when a model account is at its limit. The workload keeps its age meanwhile.

## Pages

- [From a request to a worker](placement.md) follows a request from its needs to the claim, and covers failures of each part.
- [What workloads offer to launchers](launchers.md) lists the operations for agent launches and everything else on top of workloads.
- [Launches from workflows](launches.md) shows how a workflow starts an agent, and which program runs which workflow.
- [Order of work and alternatives](steps.md) has the steps with their tests, the texts that change, and the options set aside.

## Open question

**Should an agent go on when the workflow that started it ends with an error?** The proposal says yes. The agent finishes, and people can read its result. [Launches from workflows](launches.md#a-failed-calling-workflow) shows how that works. Otherwise, a mistake in a workflow could cost hours of an agent's work. When somebody cancels the workflow, its agent always stops.

## Decided questions

The operator has decided these:

| Question | Decision |
| --- | --- |
| Can a caller still ask for one worker by its name? | No. An earlier draft of the commands had an optional `--worker`. A label on that worker does the same, and the request still says what it needs instead of where it goes |
| Can small workloads delay a large one forever? | At first, yes, because the simple order comes first. If it happens, the scheduler keeps a worker free for the workload at the head of the list |
| Does a computer keep some memory for its owner? | Yes. Each worker offers its memory less a reserve, and its configuration can change that. The right amount needs a measurement |
| When does afakt give up on a started workload whose worker is silent? | Only a person can end it. Until the worker comes back, the workload shows as unreachable, because a closed laptop looks the same as a broken one |
