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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T07:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T09:57:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T15:54:00Z"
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

The move is one change of its own. `main` has `agent run` and `agent result` under `afakt-next`. The commands that this RFC adds come after the move, and work on them starts on `af`.

- **Without aliases or a second command tree,** as the [changes rule](../../../../../rules/engineering/changes.yaml) has it.
- **Without a sign-in.** `af` reaches the server over its socket, as `afakt` does.
- **Server routes stay.** A route goes with the change that brings its replacement.
- **Code.** The command packages of `agents` and `workloads` move, together with a read-only `llm profile list`, both programs' lists of modules, the command words in `internal/cmdutil/cmdutiltest/tree.go`, and the tests under `test/e2e/`.
- **Pages.** The manual pages of the moved commands change, as do the workload and agent architecture pages with their fault pages and requirements. This RFC already changes [RFC 0018's layout](../0018-module-layout/modules.md), its [wiring](../0018-module-layout/wiring.md), [the workload model](../../engineering/architecture/workloads/model.md), [the steps of the patch](../../engineering/architecture/workspaces/contents.md#the-patch), and the draft requirement [`patch-at-end`](../../../../../requirements/supervisor/patch-at-end.yaml).

## The starter of a run

A separate RFC defines how an agent outside a workload authenticates. From it, this RFC needs one thing. Each run records its starter: the caller's principal, plus the harness, model, and session ID that the session claims. `--session` filters by that. The server never authorizes by a claimed value. Before that RFC exists in code, a run doesn't have a session, and `--label` finds it.

## Needs of the commands and real builds

A real build needs each of these. The commands also rely on the last two, for a run that gets through a crash, a limit, or a stop of its worker.

| Need | On `main` | Design |
| --- | --- | --- |
| More than one workload on a worker | One at a time | [Scheduling](../../engineering/architecture/workloads/scheduling.md#more-than-one-workload-on-a-worker) |
| CPUs and memory for each run | Fixed at 4 CPUs and 6 GiB | [Needs of a workload](../../engineering/architecture/workloads/scheduling.md#needs-of-a-workload) |
| Time limits over 2 hours | At most 2 hours. In this design: 6 hours | [Agent spec](../../engineering/architecture/agents/spec/fields.md) |
| A provider's account at its limit | The run fails | [An account at its limit](../../engineering/architecture/agents/execution.md#an-account-at-its-limit) |
| A repository in the run | `--repo` clones a public one, without a credential | [Workspace contents](../../engineering/architecture/workspaces/contents.md) |
| A task with a state of its own, which continues in a new launch | The server stores a launch without a task, and none continues another | [After a crash](../../engineering/architecture/agents/tasks-and-conversations.md#after-a-crash) and [the end of a run](wait-and-events.md#the-end-of-a-run) |
| A workload that goes on without its worker | Not yet, as [While the worker is down](wait-and-events.md#while-the-worker-is-down) says | [Adoption](../../engineering/architecture/workloads/supervision.md#adoption) |

## Order of the work

1. **The first slice is the patch.** At the end of a run in a repository, the supervisor gets a [patch](results.md#the-patch) from the guest, with each committed file. The worker sends it to the server, which keeps it on the launch, and `GET /api/v1/agent-launches/{id}/patch` returns it. It doesn't need the task record, and the route can work before the commands move. The [`diff`](results.md#af-agent-diff) command comes with the move.
2. **Move** `agent` and `workload` to `af`, and add `diff`.
3. **Server:** give a run a task with a state of its own, above its launches. Each request has a key. An old launch's row points to the one that continues it. Launch events get a cursor, and patches and output stay after every end.
4. **Commands:** `wait`, `list`, `view`, and `stop` come first. Then come `result` with files, `logs`, `events`, and `delete`.

`wait` depends only on the server's record of tasks and launches. The needs of builds go along in parallel.

## Later

- Delivery of an end into a session without a running command, such as a subscription, a channel of the Model Context Protocol (MCP), or `codex queue`.
- Streaming: live output, and a `--watch` option on `events`.
- A queue's order and holds, chaining one run after another, and continuation with another harness.
- A native way into `agy`, if `agy` gets one.
- Approvals from the command line, with [passkeys](../0022-passkeys-and-oauth/index.md).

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
| [Agent execution](../../engineering/architecture/agents/execution.md#the-command-af-agent-run) | `get` becomes `view`, `kill` becomes `stop`, and `run` loses `--wait` |
| Draft requirements [`agent-output`](../../../../../requirements/command-line-tool/agent-commands/agent-output.yaml), [`agent-wait-ends-early`](../../../../../requirements/command-line-tool/agent-commands/agent-wait-ends-early.yaml), [`agent-launch-id`](../../../../../requirements/command-line-tool/agent-commands/agent-launch-id.yaml), [`agent-result`](../../../../../requirements/command-line-tool/agent-commands/agent-result.yaml), [`agent-exit-status`](../../../../../requirements/command-line-tool/agent-commands/agent-exit-status.yaml), and [`agent-control-sequences`](../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml) | They mention `run --wait`, and have to use `wait` and `result` instead |
| [Agent spec](../../engineering/architecture/agents/spec/fields.md#fields-of-the-agent-spec) | The template turns on the output folder and accepts a results schema |
| [Tasks and conversations, launches](../../engineering/architecture/agents/tasks-and-conversations.md#launches) | A task has a state of its own, and a continued launch has the ID of its successor |
| RFC 0003's [overview](../0003-workload-commands/index.md), [commands](../0003-workload-commands/commands.md), and [behaviors](../0003-workload-commands/behaviors.md) | They use `af workload` in place of `afakt workload` |
| Draft requirement [`agent-start-unsure`](../../../../../requirements/command-line-tool/agent-commands/agent-start-unsure.yaml) | `run` [sends its request again](commands.md#af-agent-run) with the same key |
| [Agent command-line rules](../../../../../rules/design/ux-cli-agent.yaml) | `ux-cli-agent-001` finds `agy`. `ux-cli-agent-002` and `-010` get an exception for the patch of [`agent diff`](results.md#af-agent-diff) |

## Drafts of requirements and faults

The changes that build each step bring the records.

### Requirements

- **Runs outlast their clients.** When a command or a session ends, the runs that it started go on.
- **One run for each request.** When `run` sends a request again, the server makes at most one run.
- **No false end.** `wait` reports an outcome only if the server returned it, and returns for a run only once its task has ended.
- **A whole patch or none.** `diff` prints all the bytes that the guest sent, or fails.
- **Earlier ends.** `wait` reports an end that happened before it started.
- **Complete reads of events.** A read after a cursor returns every later change of the runs that still exist, in order, or fails with `cursor-expired` so that the caller knows to load the list again.
- **Agent output** applies without an option in Claude Code, Codex, and `agy`.

### Faults

| Fault | Leads to | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- |
| The server doesn't answer `wait` for 5 minutes | The session doesn't know how its run ends | Exit with `server-unreachable` and the command to run again | 2 | 2 | 4 |
| A harness ends the background `wait` before the run ends | The session misses the end until it asks again | Running `wait` again is safe | 2 | 3 | 6 |
| A worker is down when a run ends | The session learns of the end late | The run shows as under way, with `WorkerUnreachable`, until the worker is back | 2 | 2 | 4 |
| A read after a cursor from a restored database | The caller would miss changes | HTTP 410 and `cursor-expired`, then load the list again | 2 | 1 | 2 |
| A patch is over its limit | The changes are only on the workload's disk | The run fails with `PatchTooLarge` | 3 | 2 | 6 |

## Threats

- **The Unix socket equals the operator.** Each program of the operator's user, also an agent session that somebody misled, can start, stop, and read runs. To the server, such a caller looks like the operator until the code has what the [authentication RFC](#the-starter-of-a-run) decides.
- **A hostile archive.** `result --output-dir` and `--workspace-dir` unpack an archive that a guest made onto the caller's computer. `af` follows the [rules for unpacking for a person](../../engineering/architecture/workspaces/trust.md#unpacking-for-a-person). It writes only into a new folder, with limits on number and size, and refuses an entry that leads out of the folder or is a `.git`. The files, like a patch, are still a stranger's work, so a session doesn't run them unread.
