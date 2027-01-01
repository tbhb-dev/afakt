---
type: RFC
title: Essential agent commands
description: Proposes the commands with which agent sessions start runs, wait for their end, and read what they left.
x-afakt-id: 01mb7fhdw9es6twqyy2grsk1hv
x-afakt-label: RFC-0026
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T02:05:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T02:05:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T04:58:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:00:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:50:00Z"
tags: [agents, cli, events, workloads]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Essential agent commands

## Summary

Agent sessions in Claude Code, Codex, and Antigravity (`agy`) give work to other agents. Such a session starts runs, and then it goes on with its own work until it has to know how they went. This RFC proposes the `af agent` commands for that.

Such a session runs outside any [workload](../../engineering/architecture/workloads/model.md). People can run the same commands, but their needs don't shape any.

A **run** here is an [agent task](../../engineering/architecture/agents/tasks-and-conversations.md): a prompt with one result at the end. While it runs, it can take [further messages](messages.md). Each start of the harness for a run is a [launch](../../engineering/architecture/agents/execution.md#terms). After an interruption, afakt can start another one.

## Problem

- **`main` only starts a run and reads its result.** `afakt-next agent run` queues a run and prints the launch's ID, and `agent result` reads how it ended. A session doesn't have a command that waits for the end or stops a run.
- **Sessions lose track of their runs.** An earlier launcher grew 12 watcher programs that only waited for agent runs.
- **Starts can stay unconfirmed.** In one log of that launcher, 1,166 launches stayed watched as possibly started.
- **Failed runs lose work.** A run that runs out of time can leave changes that nobody has.

## Proposal

![On the computer of the calling session, an agent session passes a command to the command line and gets an exit status and JSON back. From there, requests and messages for runs go to the REST API of afakt-server over HTTPS or the Unix socket, and IDs, states, and results come back. Runs, launches, messages, and launch events live in the server database, which the API reads and writes. Prompts, messages, output, and patches go into the content store. Over HTTPS, a worker sends the API its reports with output and patches, and gets reservations and stops back. That worker passes the prompt and any stop to the agent workload over the control socket. When the workload ends, its supervisor tells the API over HTTPS. Messages and cancels go to the workload over the Agent Client Protocol through the workload proxy, and the updates of each turn come back the same way.](./overview.d2)

| Command | What the session gets |
| --- | --- |
| [`af agent run`](commands.md#af-agent-run) | The ID of a new run, as soon as the server accepts it |
| [`af agent send`](messages.md#af-agent-send) | A further message to a run that's under way |
| [`af agent wait`](wait-and-events.md#af-agent-wait) | An exit status when the run, or the first of a group, has ended |
| [`af agent result`](results.md#af-agent-result) | The outcome, the answer, the results, and the files |
| [`af agent diff`](results.md#af-agent-diff) | The changes in the workspace, as one patch |
| [`af agent logs`](commands.md#af-agent-logs) | A bounded part of the stored output |
| [`af agent list`, `view`, and `stop`](commands.md#af-agent-list-view-stop-and-delete) | Its runs, one run, and the end of one |
| [`af agent events`](wait-and-events.md#af-agent-events) | The changes of state after a cursor, in one read |

## Scope

This RFC covers a session's side of a run, from its start to its result. Work items, pull requests, reviews, merges, and retries stay with the factory's workflows. Workflows have no launch, wait, steer, or output code of their own, because they call the [same server operations](../../engineering/architecture/agents/execution.md#agents-in-a-workflow) as `af agent`.

The RFC doesn't cover agent conversations, [callers inside a workload](programs-and-plan.md#callers-inside-a-workload), or commands mainly for people. [Later work](programs-and-plan.md#later) has its own list.

It builds on [RFC 0003](../0003-workload-commands/index.md) for the workload commands, [RFC 0018](../0018-module-layout/index.md) for the place of the code, [RFC 0019](../0019-workload-trust-boundary/index.md) for the proxy and credentials, and [RFC 0023](../0023-spiffe-identities/index.md) for identities.

## Ruled

- **`af` is the everyday program** for agents and the operator, and `afakt` is for [administration](programs-and-plan.md#af-and-afakt).
- **Losing the client doesn't stop a run.** It goes on when the command or the session that started it ends. A `workload run` in RFC 0003 can stop after a disconnect, unlike an agent run.
- **`agent wait` is the one way to learn of an end.** `agent run` returns without waiting for it.
- **A running task takes messages,** with `af agent send`.
- **`wait` watches the workload, not the worker.** A workload doesn't end because its worker does, and afakt is to fix each place where that happens today. `wait` may report that a worker is down, but doesn't return for that.
- **At a time limit, the caller gets one patch** with everything in the files. That includes uncommitted work, and afakt doesn't add a commit of its own.
- **The verb for one run is `view`,** as for a workload.
- **Every harness runs over the Agent Client Protocol (ACP) by default,** and afakt keeps support for print mode. `main` has no ACP code yet.

## Open questions

| Question | Recommendation | What another answer changes |
| --- | --- | --- |
| [What does `wait` show for a run that exits with code 0 while its worker is down?](worker-down.md#the-supervisors-report-of-the-end) | It returns, with `result-pending` and without an outcome | If it waits for the worker instead, a caller can block for the outcome, and the run shows as under way until then |

## Pages

| Page | Covers |
| --- | --- |
| [Commands](commands.md) | Shared behavior, `run`, `list`, `view`, `stop`, `delete`, and `logs` |
| [Wait and events](wait-and-events.md) | `wait` in full, its use in each harness, and `events` |
| [While the worker is down](worker-down.md) | What the commands show, and the supervisor's report of the end |
| [Results and changes](results.md) | `result` and `diff` |
| [Messages to a run](messages.md) | `send`, interrupts, the end of a task, and what each harness has to show |
| [Programs and plan](programs-and-plan.md) | `af` and `afakt`, the order of the work, later work, drafts of requirements and faults, and threats |
