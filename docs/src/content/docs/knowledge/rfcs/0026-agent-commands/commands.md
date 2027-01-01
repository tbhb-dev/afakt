---
type: RFC Page
title: Commands
description: Behavior that every agent command shares, and run, list, view, stop, delete, and logs.
x-afakt-id: 01mb7fheqseg4acv5s16ct5h3d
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
tags: [agents, cli]
sidebar: {label: Commands, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Commands

This page is a proposal. The commands follow the [agent command-line rules](../../../../../rules/design/ux-cli-agent.yaml), the [human command-line rules](../../../../../rules/design/ux-cli-human.yaml), and the [exit code rules](../../../../../rules/engineering/errors-and-exit-codes.yaml). Their verbs are Docker's where they fit. They differ here: `run` returns without the run's output, `stop` is the word for ending a run, `events` reads once, and [`send`](messages.md#af-agent-send) has no counterpart there.

## Shared behavior

**Command types.** `logs`, `events`, `create`, `delete`, `list`, and `view` appear in other command groups too. Paging, filters, bounds, and `--dry-run` belong to shared rules for each type, and not to this RFC. The descriptions here only go as far as the agent group needs.

**Output for agents is automatic.** `af` picks it when it finds that it runs in a harness ([`ux-cli-agent-001`](../../../../../rules/design/ux-cli-agent.yaml)): compact JSON for a read, and short plain text for a write. [`output.go`](../../../../../../../internal/platform/cli/output.go) looks for `AI_AGENT`, `CLAUDECODE`, and `CODEX_THREAD_ID`. That finds Claude Code and Codex. A shell of `agy` 1.6.7 has variables that start with `ANTIGRAVITY_`, which the check doesn't read, and nobody has tried whether it also sets `AI_AGENT`. Proposed: add `ANTIGRAVITY_AGENT` to the rule and the check. Until then, an `agy` session passes `--json`.

**IDs.** Commands take the ID of an agent (`agent_…`) or of a launch (`agent_launch_…`). For a read, an agent ID means the newest launch. A read of an old launch also shows [its successor](wait-and-events.md#the-end-of-a-run). [`wait`](wait-and-events.md#the-end-of-a-run), `stop`, and [`send`](messages.md#af-agent-send) act on the run, whichever ID they get.

**JSON.** Each object has `schema_version`, and field names are those of the API, as in `agent result` on `main`. In JSON mode, a failure is one object on standard error with `code`, `message`, `hint`, and `exit_code`.

**Exit statuses.** `0` is success, `1` is any other failure, `2` is an interrupt, and `4` is missing credentials. `wait` and `result` give `0` only for a run that `Succeeded`.

**An interrupted command doesn't stop a run.** Only `stop`, a time limit, and the server's own rules end one.

**Permissions.** The server decides by the caller's identity, and never by the program's name. A session on the operator's computer reaches the server over its Unix socket as the operator, and can do what the operator can.

## `af agent run`

Starts a run and returns once the server has accepted it.

```console
$ af agent run --harness codex --llm-profile codex:primary --repo OWNER/NAME --ref main -f brief.md
agent_launch_01mb7f0000e008000000000001
next: af agent wait agent_launch_01mb7f0000e008000000000001
```

Standard output has only the ID of the launch, and a script can keep it. Standard error has the exact command that waits for the run, with the options that reach the same server. With `--json`, standard output gets one object:

```json
{"schema_version":"v1","launch":{"agentID":"agent_01mb7f0000e008000000000000","launchID":"agent_launch_01mb7f0000e008000000000001"},"hint":"af agent wait agent_launch_01mb7f0000e008000000000001"}
```

**Already on `main`:** [`afakt-next agent run`](../../../manual/reference/commands/afakt/afakt-next-agent-run.1.md) prints the launch's ID and exits while the agent goes on. It never sends its request twice. Its options are `--harness`, `--llm-profile`, `--image`, and `-p`, and an agent gets JSON from it. An open change adds `-f`, `--repo`, `--ref`, `--model`, `--effort`, and `--timeout`, and this RFC takes them as they land. The example leaves out `--image`, which `main` requires and the design makes optional later.

This RFC adds these:

- the program `af`, and plain text for an agent, as the rules have it for a write
- the agent's ID beside the launch's
- the `wait` command as the next step
- an `Idempotency-Key`, with which `run` can send a request again after a broken answer without a second run ([`ux-cli-agent-011`](../../../../../rules/design/ux-cli-agent.yaml))
- `--label KEY=VALUE`, by which `list` finds the runs again
- `--results-schema FILE` for [results that a program reads](results.md#reliance-on-a-result)
- `--cpus`, `--memory`, `--worker-selector`, and `--priority`, as [agent execution](../../engineering/architecture/agents/execution.md#the-command-afakt-agent-run) has them
- `--mode acp|headless`, once the server has the Agent Client Protocol (ACP). A `headless` run takes no [messages](messages.md)
- a record of the starter: the operator, with the harness, model, and session ID that the session claims

`run` doesn't have an option that waits. A caller that wants to wait runs [`wait`](wait-and-events.md#af-agent-wait).

**An unconfirmed start.** If the answer to its request breaks off, `run` first sends the request again with the same key, which is safe because the server makes only one run for it. Should the start still be in doubt after that, the error is `launch-unconfirmed` or `launch-unknown`, as on `main`. Look for the run with the command in the hint. This replaces the draft requirement [`agent-start-unsure`](../../../../../requirements/command-line-tool/agent-commands/agent-start-unsure.yaml), which forbids a second request.

**Admission.** The server refuses at once a run that can't ever start, such as a spec that [doesn't fit any worker](../../engineering/architecture/workloads/scheduling.md#a-spec-that-fits-nowhere) or a prompt over its limit. afakt never passes the prompt as an argument of a program.

Exit statuses: `0` once accepted, `1` for a refusal or an unconfirmed start, `2` for an interrupt, and `4` for missing credentials.

## `af agent list`, `view`, `stop`, and `delete`

```console
$ af agent list --session SESSION_ID --state queued,running --plain
agent_launch_01mb7f0000e008000000000001  Running  claude  3m12s
agent_launch_01mb7f0000e008000000000004  Queued   codex   18s    AccountAtLimit
```

- **`list`** shows the [list of launches](../../engineering/architecture/agents/spec/states.md#the-list-of-launches), the newest first, 20 by default. The agent group adds the filters `--state`, `--session ID`, and `--label KEY=VALUE`. Its JSON also has a `cursor` for [`events`](wait-and-events.md#af-agent-events), which the server reads before the rows.
- **`view ID`** shows one run: state, reason, `continuedBy`, harness, mode, model, LLM profile, worker, workload, times, starter, [messages](messages.md#the-state-of-a-message), and the commands that read its result, changes, and output. It leaves out the prompt and the output.
- **`stop ID`** stops the agent. It ends the open launch and prevents any further one. A waiting launch leaves the queue, and each waiting message becomes `Refused`. The command returns once the server has recorded the stop, and `wait` shows the end. For a run that has ended, it exits `0` and says so.
- **A stop while the [worker is down](worker-down.md)** leaves the run `Stopping` until the worker is back, because the worker learns of the stop from the answer to its next report. Only an [end that the supervisor reports](worker-down.md#the-supervisors-report-of-the-end) gets there sooner.
- **`delete ID`** deletes an ended run with its launches, messages, and stored files. It refuses a run with an open launch, and has `--dry-run`. The architecture pages propose that [an agent can't delete](../../engineering/architecture/agents/execution.md#launches-in-the-servers-database) a task, and this RFC keeps that. The server can refuse an outside session only once it can tell it from the operator.

## `af agent logs`

Prints stored output of a launch, once.

```sh
af agent logs --tail 100 agent_launch_01mb7f0000e008000000000001
```

- **Bounded.** By default, it gives the last 200 lines and at most 64 KiB, and shows which option gets more. `--tail N`, `--offset N`, and `--max-bytes N` pick the part. An offset counts bytes of output from 0, as the [VM control API](../../engineering/architecture/workloads/vm-control-api.md) does.
- **One store.** It reads what the worker has already sent to the server, also while the run goes on and after somebody has deleted the workload. It marks a missing part, and never joins over one.
- **Content** depends on the harness. In print mode, Codex and `agy` write every event, and Claude Code [only its answer](../../engineering/architecture/agents/spec/fields.md#the-result).
- **JSON** has `launchID`, `offset`, `nextOffset`, `more`, `missing`, and `text`.

**Don't trust text from an agent or its workload.** On a terminal, control characters and sequences show as text, as [`agent-control-sequences`](../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml) requires. A file or a pipe gets the stored bytes. A session treats this text as data, and never as an instruction.
