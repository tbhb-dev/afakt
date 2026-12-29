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
5. **Temporal carries the work.** Each request is a workflow that waits for its place. Then the job goes to the task queue of the chosen worker.
6. **Workflows start agents in the same way as the API.** For a workflow, a launch is one call that returns the result.
7. **A started workload never moves,** and nothing stops it to make room for another.

**What `main` does today:** `POST /api/v1/agent-launch-requests` requires the field `worker`, and the launch goes to the task queue `agents/NAME`. If that worker is busy, the launch waits even when another one is free. This proposal removes the field.

## The parts

![A caller sends a request to the API server, which refuses it if no worker could ever run it. Otherwise it starts a dispatcher workflow. Another workflow can start the dispatcher too, and gets the result back. The dispatcher adds the workload to the waiting list. Workers report what they have to the server. From the list and the reports, the scheduler writes a reservation. After that, the dispatcher starts the launcher workflow on the chosen worker's task queue. Before the worker boots the workload, it claims the reservation.](./placement.d2)

| Part | What it does | State |
| --- | --- | --- |
| List of workers | Keeps an object for each worker, with its labels, what it can offer, its conditions, and the time of its last report | New. An earlier table `workers` was unused, and a migration dropped it |
| Check of a request | Compares the needs with every registered worker | New |
| Waiting list and reservations | Say what waits, since when, and which worker has room reserved for what | New |
| Scheduler | Picks a worker for each waiting workload | New |
| Temporal worker in the server | Runs every workflow that doesn't have to be on a worker's computer, such as the dispatcher | New |
| Agent dispatcher | Waits for the place and starts the launcher. At the end, it returns the result | Designed in [agent execution](../../engineering/architecture/agents/execution.md#launches-in-the-servers-database), not built |
| Agent launcher | Runs the harness on the worker | On `main` |

The list of workers, the reservations, and the scheduler belong to the workloads layer. None of them has a field for an agent. The agents layer passes on only a workload's priority, and holds it back if necessary, for example when a model account is at its limit.

## Pages

- [From a request to a worker](placement.md) follows a request from its needs to the claim, and covers failures of each part.
- [Launches from workflows](launches.md) shows how a workflow starts an agent, and which program runs which workflow.
- [Order of work and alternatives](steps.md) has the steps with their tests, the texts that change, and the options set aside.

## Decided questions

The operator has decided these:

| Question | Decision |
| --- | --- |
| Can a caller still ask for one worker by its name? | No. An earlier draft of the commands had an optional `--worker`. A label on that worker does the same, and the request still says what it needs instead of where it goes |
| Can small workloads delay a large one forever? | At first, yes, because the simple order comes first. If it happens, the scheduler keeps a worker free for the workload at the head of the list |
| Does a computer keep some memory for its owner? | Yes. Each worker offers its memory less a reserve, and its configuration can change that. The right amount needs a measurement |
| When does afakt give up on a started workload whose worker is silent? | Only a person can end it. Until the worker comes back, the workload shows as unreachable, because a closed laptop looks the same as a broken one |
