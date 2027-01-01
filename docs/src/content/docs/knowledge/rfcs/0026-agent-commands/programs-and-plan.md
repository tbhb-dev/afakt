---
type: RFC Page
title: Programs and plan
description: Which program has which commands, the order of the work, later work, callers that another RFC covers, drafts of requirements and faults, and the threats.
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:50:00Z"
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

## Needs of the commands and real builds

A real build needs each of these. The commands also rely on the last two, for a run that gets through a crash, a limit, or a stop of its worker.

| Need | On `main` | Design |
| --- | --- | --- |
| More than one workload on a worker | One at a time | [Scheduling](../../engineering/architecture/workloads/scheduling.md#more-than-one-workload-on-a-worker) |
| CPUs and memory for each run | Fixed at 4 CPUs and 6 GiB | [Needs of a workload](../../engineering/architecture/workloads/scheduling.md#needs-of-a-workload) |
| Time limits over 2 hours | At most 2 hours. Proposed: 6 hours | [Agent spec](../../engineering/architecture/agents/spec/fields.md) |
| A provider's account at its limit | The run fails | [An account at its limit](../../engineering/architecture/agents/execution.md#an-account-at-its-limit) |
| A repository in the run | `agent run` starts in an empty folder | [Workspace contents](../../engineering/architecture/workspaces/contents.md) |
| A task with a state of its own, which continues in a new launch | The server doesn't store a launch, and none continues another | [After a crash](../../engineering/architecture/agents/tasks-and-conversations.md#after-a-crash) and [the end of a run](wait-and-events.md#the-end-of-a-run) |
| A workload that goes on without its worker | Not yet, as [While the worker is down](worker-down.md#a-workload-without-its-worker) says | [Adoption](../../engineering/architecture/workloads/supervision.md#adoption) |

## Order of the work

1. **Move** `agent` and `workload` to `af`.
2. **Server:** store tasks and launches in the database. A task has its own state. Each request has a key. An old launch's row points to the one that continues it. Launch events get a cursor, and patches and output stay after every end.
3. **Commands:** `wait`, `list`, `view`, and `stop` come first. Then come `result` with files, `diff`, `logs`, `events`, and `delete`.
4. **The supervisor's [report of the end](worker-down.md#the-supervisors-report-of-the-end),** on the workload API, once a workload goes on without its worker.
5. **The Agent Client Protocol (ACP),** then [`send`](messages.md) for each harness that passes its [trials](messages.md#harness-abilities).

`wait` depends only on the server's record of tasks and launches, and is the first new command. Before step 4, a run that ends while its worker is down shows as under way until the worker is back. The needs of builds go along in parallel.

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
| [States of a launch](../../engineering/architecture/agents/spec/states.md#outcomes-and-reasons) | The reason `CancelIgnored` for `Failed`, and the state `Collecting` |
| [Tasks and conversations, launches](../../engineering/architecture/agents/tasks-and-conversations.md#launches) | A task has a state of its own, and a continued launch has the ID of its successor |
| [RFC 0003's commands](../0003-workload-commands/commands.md) | Its command examples use `af workload` in place of `afakt workload` |
| Draft requirement [`agent-start-unsure`](../../../../../requirements/command-line-tool/agent-commands/agent-start-unsure.yaml) | `run` [sends its request again](commands.md#af-agent-run) with the same key |
| [RFC 0023's routes](../0023-spiffe-identities/tokens-and-routes.md#workload-api), its limits, and [the rights of a hostile worker](../0023-spiffe-identities/tokens-and-routes.md#rights-of-a-hostile-worker) | The workload API takes `POST /v1/workload-instances/{id}/outcome`, with a body of up to 64 KiB |
| [Supervision, end](../../engineering/architecture/workloads/supervision.md#end) | The supervisor reports the outcome to the server before it exits |
| [Scheduling, the end of an instance](../../engineering/architecture/workloads/scheduling.md#the-end-of-an-instance) | The outcome can arrive from the supervisor before the worker's message |
| [Launches in the database](../../engineering/architecture/agents/execution.md#from-the-agent-to-the-result) | The agent dispatcher acts on a recorded outcome, also before the worker has given up the instance |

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
| [Message state](../../../../../attributes/agent-conversation-message-state.yaml) | A task's messages get the same states, plus `Delivering` and `DeliveryUnknown`. `Refused` means that the run ended first |
| The mockup and text of [RFC 0016, the conversations screen](../0016-conversations-screen/index.md) | Both say that a task takes no messages. Whether the screen gets a composer for a task is for that screen to decide |

## Drafts of requirements and faults

The changes that build each step bring the records.

### Requirements

- **Runs outlast their clients.** When a command or a session ends, the runs that it started go on.
- **One run for each request.** When `run` sends a request again, the server makes at most one run.
- **One message for each request.** When `send` sends a request again, the server stores at most one message and cancels at most one turn.
- **No lost message.** An accepted message gets a turn, or shows as `Refused` or `DeliveryUnknown`.
- **One delivery at most.** By itself, the server never hands a message to a harness twice.
- **Unchanged messages.** The harness gets the text that the sender gave.
- **No false end.** `wait` reports an outcome only if the server returned it, and returns for a run only once its task has ended or its outcome is pending behind a worker that's down.
- **Ends without the worker.** `wait` learns of the end of a workload while the worker is down, if the supervisor can reach the server.
- **Earlier ends.** `wait` reports an end that happened before it started.
- **Complete reads of events.** A read after a cursor returns every later change of the runs that still exist, in order, or fails with `cursor-expired` so that the caller knows to load the list again.
- **Agent output** applies without an option in Claude Code, Codex, and `agy`.

### Faults

| Fault | Leads to | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- |
| The server doesn't answer `wait` for 5 minutes | The session doesn't know how its run ends | Exit with `server-unreachable` and the command to run again | 2 | 2 | 4 |
| A harness ends the background `wait` before the run ends | The session misses the end until it asks again | Running `wait` again is safe | 2 | 3 | 6 |
| A worker is down when a run ends | Output and patch arrive late | `wait` returns on the supervisor's report, and the worker delivers when it's back | 2 | 2 | 4 |
| A harness ignores a cancel | An interrupting message waits | afakt ends the harness after 30 seconds and continues the task | 2 | 2 | 4 |
| A restart interrupts the handover of a message | The sender doesn't know whether the agent got it | `DeliveryUnknown`, not sent again. The sender decides | 2 | 2 | 4 |
| A read after a cursor from a restored database | The caller would miss changes | HTTP 410 and `cursor-expired`, then load the list again | 2 | 1 | 2 |
| A patch is over its limit | The changes are only on the workload's disk | The run fails with `PatchTooLarge` | 3 | 2 | 6 |

## Threats

- **Kept text of messages.** The server keeps each message with the task's prompt until somebody deletes the task, and deletion isn't in the first build. A sender can paste a secret into one. Whoever reads the server's files reads it, although `view` doesn't show it.
- **The Unix socket equals the operator.** Each program of the operator's user, also an agent session that somebody misled, can start, stop, and read runs, and send them messages. To the server, such a caller looks like the operator until the code has what the [authentication RFC](#the-starter-of-a-run) decides.
- **ACP crosses the workload proxy.** The proxy reads the guest. A hostile guest, or a proxy that it took over, can forge updates or withhold them. That covers the answer, and the update that makes a message `Delivered`. It also reads the messages that go to its own workload. For that reason, the server limits the size of updates, and treats them as claims.
- **A stolen supervisor token** can [end one launch falsely](worker-down.md#a-hostile-worker).
