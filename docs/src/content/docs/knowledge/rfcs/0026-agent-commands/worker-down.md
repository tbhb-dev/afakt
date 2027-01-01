---
type: RFC Page
title: While the worker is down
description: A workload goes on without its worker. What the commands show then, how the supervisor reports the end of a run, and which report counts.
x-afakt-id: 01mb8039sbf2vbrccz919315f5
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T06:50:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:50:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, cli, workloads]
sidebar: {label: While the worker is down, order: 2.5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# While the worker is down

**`wait` watches the workload, and not the worker.** The rest of this page is a proposal for how.

## A workload without its worker

This RFC relies on one thing: a workload goes on when its worker stops, restarts, or gets an update, as [supervision](../../engineering/architecture/workloads/supervision.md#adoption) designs it. `main` doesn't do that yet. The supervisor ends the virtual machine when its worker leaves, through the life pipe in [`serve.go`](../../../../../../../internal/modules/workloads/internal/adapters/vmprovider/serve.go). An open change fixes that in parts.

## Commands in the meantime

- **`wait` returns** when runs end, at `--timeout`, or without an answer from the server. A worker that's down is none of these.
- **When `wait` answers anyway,** an entry may have `reason: WorkerUnreachable`, a [reason of an open launch](../../engineering/architecture/agents/spec/states.md#states). A row of `view` and `list` may have it too.
- **[`stop`](commands.md#af-agent-list-view-stop-and-delete) waits for the worker.**

An alarm for a worker that's down is the server's matter, and belongs to [the scheduler's pages](../../engineering/architecture/workloads/scheduling.md#failures).

## The supervisor's report of the end

Today the worker alone sends the end of an instance, and [RFC 0023](../0023-spiffe-identities/tokens-and-routes.md#worker-api) keeps `/outcome` and `/end` on the worker API. When a run ends while its worker is down, it shows as running until the worker is back.

**Proposed: the supervisor reports the outcome and exit code too, on its own connection to the server.** Its route is `POST /v1/workload-instances/{id}/outcome` on the [workload API](../0023-spiffe-identities/tokens-and-routes.md#workload-api), with the supervisor's token for that service. This fits the supervision design, where a supervisor [tells a connected server](../../engineering/architecture/workloads/supervision.md#end) at the end. On `main`, it already [records what a workspace started with](../../../../../../../internal/modules/workloads/internal/adapters/supervisor/workspace.go) through the server's socket, and the workload API takes that record with a token. As with the worker's `/outcome`, the server stores the instance's outcome and nothing else. The claim on the instance stays, and so do its room and the output disk. The supervisor writes its record of the end, tries the report for up to 1 minute (proposed), and exits. Output, patch, and files still go through the worker.

What they mean for the launch depends on the exit:

| Reported end | Launch |
| --- | --- |
| A time limit, or another exit code than 0 | `Ended` with its outcome, such as `TimedOut` or `Failed`, which is final |
| Exit code 0 | `Collecting` (proposed), without an outcome. `Succeeded` also depends on the [output folder](../../engineering/architecture/workloads/input-output.md#output) and the patch, and in print mode on the answer |

- **While the worker reports,** `wait` goes on until the worker's message, so the result is there when it returns.
- **While the worker is down,** which the server says after a minute without a report, `wait` returns with what the supervisor reported, with `collection: "Pending"`. A `Collecting` run then counts as over, also for `--any`, and exits `1` with `result-pending`.
- **The run can go on.** A report ends a launch. If [afakt continues the task](wait-and-events.md#the-end-of-a-run), `wait` doesn't return, and the next launch waits for the worker that has the disks.

Once the worker delivers, a `Collecting` launch gets its outcome, which `view`, `events`, and a later `wait` show. Until then, a further `wait` returns at once, so a caller can't block for that outcome. That's one of the [open questions](index.md#open-questions).

## When both reports arrive

- **The first stored outcome is the one that counts,** as for the worker's own [two messages](../../../../../../../internal/modules/workloads/internal/app/instance_result.go). A later report with another outcome or exit code changes neither, and the server logs the difference (proposed). The worker's end still closes the output and records the patch. It also frees the room.
- **When the worker's end comes first,** the instance is over, and its tokens [stop working](../0023-spiffe-identities/lifecycle.md#the-end-of-an-instance). The supervisor gets `InstanceEnded`, and does nothing more.
- **What the worker delivers for exit code 0** settles the launch. That isn't a difference between reports.

## What only the worker can report

- **A supervisor that crashed,** or a computer that went down. Nobody wrote a record of the end, and the worker reports `Lost` when it's back.
- **The output, the patch, the files,** and the cleanup that frees the room.
- **An end that the supervisor couldn't send,** because it couldn't reach the server or had no valid token. After a sleep, or 24 hours without its worker, [only the worker gets it a new one](../0023-spiffe-identities/lifecycle.md#renewal). The run shows as under way until then.

## A hostile worker

**It gains nothing new.** Its claim already gets it the workload's token, and the worker API already takes a [false outcome for its own instances](../0023-spiffe-identities/tokens-and-routes.md#rights-of-a-hostile-worker). A token is good for one instance of one workload, and no longer than that instance.

One thing does change. Somebody who steals a supervisor's token alone can end that launch with a false outcome, which then stays. The workload proxy [never has that token](../../engineering/architecture/workloads/identity.md#from-the-workload-to-the-server), so a guest that takes over its proxy can't. As today, the exit code comes from the guest.
