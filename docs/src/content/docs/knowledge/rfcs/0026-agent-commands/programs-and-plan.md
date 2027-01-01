---
type: RFC Page
title: Programs and plan
description: Which program has which commands, the order of the work, later work, callers that another RFC covers, and drafts of requirements, faults, and alarms.
x-afakt-id: 01mb7fhgbcea5t82t955wc63my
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
x-afakt-relations: {part-of: [index.md]}
tags: [agents, cli, workloads]
sidebar: {label: Programs and plan, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Programs and plan

## `af` and `afakt`

`af` is the everyday program of agents as well as the operator. `afakt` is for administration. The server authorizes by the caller's identity, and never by the program.

| Program | Commands |
| --- | --- |
| `af` | `agent`, `workload` with the behavior of [RFC 0003](../0003-workload-commands/index.md), `llm profile list` without secret names or values, `kb`, `pr`, and `version` |
| `afakt` | `server`, `worker`, `secret`, `llm` profiles and accounts, `policy`, `limits`, `admin`, `config`, `version`, and forced cleanup such as `workload delete --force` |

### The move to `af`

The move is one change of its own. `main` has `agent run` and `agent result` under `afakt-next`, and the open change with the options of `run` merges first. The parts that this RFC adds come after the move, and work on them starts on `af`.

- **Without aliases or a second command tree,** as the [changes rule](../../../../../rules/engineering/changes.yaml) has it.
- **Without a sign-in.** `af` reaches the server over its socket, as `afakt` does.
- **Server routes stay.** A route goes with the change that brings its replacement.
- **Code.** The command packages of `agents` and `workloads` move, together with a read-only `llm profile list`, both programs' lists of modules, the command words in `internal/cmdutil/cmdutiltest/tree.go`, and the tests under `test/e2e/`.
- **Pages.** The manual pages of the moved commands change, as do the workload and agent architecture pages with their fault pages and requirements. This RFC already changes [RFC 0018's layout](../0018-module-layout/modules.md), its [wiring](../0018-module-layout/wiring.md), and [the workload model](../../engineering/architecture/workloads/model.md).

## The starter of a run

A separate RFC defines how an agent outside a workload authenticates. From it, this RFC needs one thing. Each run records its starter: the caller's principal, plus the harness, model, and session ID that the session claims. `--session` filters by that. The server never authorizes by a claimed value. Before that RFC exists in code, a run doesn't have a session, and `--label` finds it.

## Needs of real builds

The commands work without these, but a build doesn't.

| Need | On `main` | Design |
| --- | --- | --- |
| More than one workload on a worker | One at a time | [Scheduling](../../engineering/architecture/workloads/scheduling.md#more-than-one-workload-on-a-worker) |
| CPUs and memory for each run | Fixed at 4 CPUs and 6 GiB | [Needs of a workload](../../engineering/architecture/workloads/scheduling.md#needs-of-a-workload) |
| Time limits over 2 hours | At most 2 hours. Proposed: 6 hours | [Agent spec](../../engineering/architecture/agents/spec/fields.md) |
| A provider's account at its limit | The run fails | [An account at its limit](../../engineering/architecture/agents/execution.md#an-account-at-its-limit) |
| A repository in the run | `agent run` starts in an empty folder | [Workspace contents](../../engineering/architecture/workspaces/contents.md) |

## Order of the work

1. **Move** `agent` and `workload` to `af`.
2. **Server:** keep runs and launches in the database, with a key for each request. Record launch events with a cursor. Keep patches and output after every end.
3. **Commands:** `wait`, `list`, `view`, and `stop` come first. Then come `result` with files, `diff`, `logs`, `events`, and `delete`.
4. **The Agent Client Protocol (ACP),** then [`send`](messages.md) for each harness that passes its [trials](messages.md#harness-abilities).

`wait` depends only on the server's record of launches, and is the first new command. The needs of builds go along in parallel.

## Later

- Delivery of an end into a session without a running command, such as a subscription, a channel of the Model Context Protocol (MCP), or `codex queue`.
- Streaming: live output, and a `--watch` option on `events`.
- A queue's order and holds, chaining one run after another, and continuation with another harness.
- A native way into `agy`, if `agy` gets one.
- Approvals from the command line, with [passkeys](../0022-passkeys-and-oauth/index.md).

This RFC doesn't cover agent conversations or commands mainly for people.

## Callers inside a workload

A run that starts other runs from inside its workload needs an RFC of its own, which isn't on the critical path. That RFC takes over these:

- access for `af` from a workload, which [needs RFC 0023's step 4](../0023-spiffe-identities/changes-and-plan.md#steps)
- the rights of a parent over its children
- limits on a tree of runs, and stopping a tree
- the workload commands for agents

A ruling already settles one point: **a parent's end leaves its children running.**

## Changes elsewhere

| Page or record | Change |
| --- | --- |
| [Agent execution](../../engineering/architecture/agents/execution.md#the-command-afakt-agent-run) | `get` becomes `view`, `kill` becomes `stop`, and `run` loses `--wait` |
| Draft requirements [`agent-output`](../../../../../requirements/command-line-tool/agent-commands/agent-output.yaml), [`agent-wait-ends-early`](../../../../../requirements/command-line-tool/agent-commands/agent-wait-ends-early.yaml), [`agent-launch-id`](../../../../../requirements/command-line-tool/agent-commands/agent-launch-id.yaml), [`agent-result`](../../../../../requirements/command-line-tool/agent-commands/agent-result.yaml), [`agent-exit-status`](../../../../../requirements/command-line-tool/agent-commands/agent-exit-status.yaml), and [`agent-control-sequences`](../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml) | They mention `run --wait`, and have to use `wait` and `result` instead |
| [Agent spec](../../engineering/architecture/agents/spec/fields.md#fields-of-the-agent-spec) | The template turns on the output folder and accepts a results schema |
| [States of a launch](../../engineering/architecture/agents/spec/states.md#outcomes-and-reasons) | The reason `CancelIgnored` for `Failed`. `Unreachable` is a state in the answer of `wait` only |

Messages to a task change these places too:

| Page or record | Change |
| --- | --- |
| [Tasks and conversations, routes](../../engineering/architecture/agents/tasks-and-conversations.md#routes) | The sentence “Tasks take no messages” goes. A task gets `POST` and `GET /api/v1/agent-tasks/{id}/messages` |
| The same page: [fields](../../engineering/architecture/agents/tasks-and-conversations.md#fields), [launches](../../engineering/architecture/agents/tasks-and-conversations.md#launches), [root](../../engineering/architecture/agents/tasks-and-conversations.md#root), and [after a crash](../../engineering/architecture/agents/tasks-and-conversations.md#after-a-crash) | A task's work also comes from messages, the last turn gives its result, a message to it can't set `root`, and waiting messages follow a continuation |
| [Agent execution, more work](../../engineering/architecture/agents/execution.md#more-work-for-an-agent) | Tasks take messages too, and never start a new launch for one |
| [From the agent to the result](../../engineering/architecture/agents/execution.md#from-the-agent-to-the-result) | A task over ACP runs its waiting messages before afakt collects the result |
| [A lost session owner](../../engineering/architecture/agents/execution.md#a-lost-session-owner) | Waiting messages go to the task's new launch |
| [Launches that follow each other](../../engineering/architecture/agents/execution.md#launches-that-follow-each-other) | Only a conversation waits idle for a message |
| [Launches in the database](../../engineering/architecture/agents/execution.md#launches-in-the-servers-database) and [sessions](../../engineering/architecture/agents/execution.md#sessions-and-agent-start) | Deletion takes a task's messages. `afakt agent send` becomes `af agent send` |
| [Later launches, messages](../../engineering/architecture/agents/spec/later-launches.md#messages) | The sentence “A task takes no messages” goes. A task's messages don't wait for later launches |
| [Spec and routes](../../engineering/architecture/agents/spec/fields.md#one-launch-for-each-agent) | A message's limits apply to tasks, and more work for a running task is a message |
| [Faults of the agent dispatcher](../../engineering/architecture/agents/workflows/agent-dispatcher/faults.md) | A harness that ignores a cancel |
| [Audit actions](../../engineering/architecture/audit/actions.md#life-of-a-workload) | `agent-tasks.message`, with the message's ID and not its text |
| [Term: agent task](../../terms/agent-task.md) | The words “takes no messages” go |
| [Message state](../../../../../attributes/agent-conversation-message-state.yaml) | A task's messages get the same states. `Refused` means that the run ended first |
| The mockup and text of [RFC 0016, the conversations screen](../0016-conversations-screen/index.md) | Both say that a task takes no messages. Whether the screen gets a composer for a task is for that screen to decide |

## Drafts of requirements, faults, and alarms

The changes that build each step bring the records.

### Requirements

- **Runs outlast their clients.** When a command or a session ends, the runs that it started go on.
- **One run for each request.** When `run` sends a request again, the server makes at most one run.
- **One message for each request.** When `send` sends a request again, the server stores at most one message and cancels at most one turn.
- **No lost message.** An accepted message gets a turn, or shows as `Refused`.
- **Unchanged messages.** The harness gets the text that the sender gave.
- **No false end.** `wait` reports an outcome only if the server returned it, and follows a further launch that afakt starts for the task.
- **Earlier ends.** `wait` reports an end that happened before it started.
- **Complete reads of events.** A read after a cursor returns every later change of the runs that still exist, in order, or fails with `cursor-expired` so that the caller knows to load the list again.
- **Agent output** applies without an option in Claude Code, Codex, and `agy`.

### Faults

| Fault | Leads to | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- |
| The server doesn't answer `wait` for 5 minutes | The session doesn't know how its run ends | Exit with `server-unreachable` and the command to run again | 2 | 2 | 4 |
| A harness ends the background `wait` before the run ends | The session misses the end until it asks again | Running `wait` again is safe | 2 | 3 | 6 |
| A worker stops reporting while it has a run | The work stalls | `wait` returns with `worker-unreachable` (open) | 2 | 2 | 4 |
| A harness ignores a cancel | An interrupting message waits | afakt ends the harness after 30 seconds and continues the task | 2 | 2 | 4 |
| A patch is over its limit | The changes are only on the workload's disk | The run fails with `PatchTooLarge` | 3 | 2 | 6 |

### Alarm

One alarm covers a worker that stops reporting while it has a run, if the [open question](wait-and-events.md#a-silent-worker) gets its recommendation.
