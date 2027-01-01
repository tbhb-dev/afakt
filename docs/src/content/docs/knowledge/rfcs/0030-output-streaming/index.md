---
type: RFC
title: Process output and its logs
description: How afakt keeps what a workload's processes print, and how a person or an agent reads it while they run and afterward.
x-afakt-id: 01mb81t6safktr69nazrk0q3ah
x-afakt-label: RFC-0030
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
tags: [workloads, server]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Process output and its logs

## Summary

Programs in a workload print text, and somebody wants to read it: a person who watches a build, or an agent that looks for the reason of a failure. Some parts of the way from the program to the reader exist, and separate pages propose the others, with limits that don't fit together. This RFC is one design for the whole way.

1. **Each process has one log.** It has both output streams, in the order in which the guest read them, and one position that counts the bytes of both from 0.
2. **One format from the host to the reader.** The supervisor writes the log as lines of JSON. The worker sends those lines, the server stores them, and a reader gets them.
3. **The server's confirmed position decides what the worker sends next.** After a restart of the worker or the server, they go on from there, and each byte arrives once.
4. **A build never waits for the server.** If the server is away, the host keeps the newest output, up to 50 MiB. An agent's run does wait when that's full, because no limit may cost a part of its log.
5. **A gap is never silent.** It's an entry in the log, with its position and size, and the reason. A log is `Complete` only if each byte of it arrived.
6. **Live output comes within a second.** A reader gives its position and gets what it missed. Over the same request, it then follows. Others don't notice a slow one.
7. **A flood slows down the program that causes it.** Other workloads, inputs, and events go on.

![In the guest, the guest agent reads a process's output from pipes and keeps it in task logs. It sends the output over encrypted HTTP/2 to the workload proxy on the worker's host. The proxy passes the output of containers through a pipe to the supervisor, which writes entries to host logs. The worker reads those and sends them to the server over HTTPS. It leaves the position that the server confirmed in a file for the supervisor. The output of commands goes from the proxy straight to the server over HTTP/2. The server keeps segments in the stored logs over NATS, and positions in the database. A person or an agent gives the server a position and gets entries back, over HTTPS.](./path.d2)

An agent's harness doesn't change for this, and neither do its settings and variables.

## Words

`output` in the [spec of a workload](../../engineering/architecture/workloads/input-output.md#output) means files and results on a disk of their own. This RFC is about something else:

| Word | Meaning |
| --- | --- |
| Process output | The bytes that a process writes to its standard output and standard error |
| [Task log](../../terms/task-log.md) | The guest's own record of it |
| Host log | The supervisor's files on the worker's host |
| Stored log | What the server keeps |
| Log | The stored log, or for a command from `exec` the task log. It's what `logs` shows |

**Everything that a person or a program can name says `logs`:** routes and commands, and also the spec's fields and the settings. The routes under `/output/` go away. The word `output` is then only for files.

## What `af agent logs` can rely on

The draft of the agent commands (RFC 0026) has an `af agent logs` that prints a part of a launch's stored output, once. This design gives it:

| Point | What holds |
| --- | --- |
| Log | One for each launch, that of the main process of its instance, with both output streams |
| `offset`, `nextOffset` | Positions count the bytes of both streams together, from 0. `nextOffset` is where to read on |
| Part | By an offset, or by lines from the end, and never more than the caller's `maxBytes` |
| `more` | More output follows after this part |
| `missing` | Something that the caller asked for isn't in the log |
| Gaps | Answers never join over one. Each gap ends a read, and the next read starts behind it and says so |
| When | During the run, up to about a second before now. Also later, and after somebody has deleted the workload |
| How long | As long as the agent exists. [No limit and no age](retention.md#the-logs-of-agents) deletes a part of it |

With the Agent Client Protocol (ACP), the harness's standard output is a protocol between two programs. It goes into the [session's transcript](../../engineering/architecture/agents/execution.md#sessions-and-agent-start), and not into the log a second time. What's left for the log is the standard error. [Room for harness events](path.md#room-for-harness-events) says what that still needs.

Build the command after [step 12](steps.md#steps), the switch. From then on, each row of the table is true.

## Decisions to make

| Question | Recommendation | What another answer changes |
| --- | --- | --- |
| [Does the server store the output of commands from `exec`?](path.md#which-output-there-is) | No. It stays in the guest, for 10 minutes after the command's end and never longer than the instance | With a yes, people could read it after the workload's end. Whatever somebody prints in a shell, such as a key, would then stay for 30 days |
| [What happens to a program that floods its log?](limits.md#a-flood) | After 50 MiB at full speed, it gets 1 MiB a second, and waits at its next write | If it didn't wait, the log would lose most of what the program prints |
| [Does the server store the whole log of an agent's run, past the approved limit?](retention.md#the-logs-of-agents) | Yes. This changes [RFC-0019](../0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload), and its approved limit: 50 MiB for each container, where the oldest output goes first. An agent's launch may store up to 1 GiB instead, and then the instance ends with the reason `OutputLimit` | With a no, 50 MiB holds for agents too. A long run goes on, but loses the start of its transcript forever, so an agent could push out the record of what it did first. A Codex or `agy` run still gets its final answer. A `claude -p` run fails with `OutputMissing` if it loses a byte, and so does each run whose output the host drops before the server has it |
| [How much room do all logs get together?](limits.md#one-set-of-limits) | 8 GiB, in a store of their own | Less room deletes logs before their 30 days are over. Nobody has measured how much a day of work prints |
| [Does a deleted workload keep its logs?](retention.md#what-deletes-a-log) | Yes, for the rest of the 30 days. `delete --logs` takes them along | If they went at once, nobody could look up later why it failed |
| [Does afakt remove secrets from output?](security.md#secrets-in-output) | No, and it says so. A person can delete a log | A filter for known patterns misses others, and people would rely on it |
| [Does the audit log record each read of a log?](security.md#who-may-read-a-log) | No. It records each deletion | Agents read logs all the time. Among those records, nobody would find the others |
| [What does `af workload logs` print without options?](reading.md#af-workload-logs) | Everything that's kept. In a harness, or with `--json`, the last 200 lines, up to 64 KiB | The whole output is an approved requirement. A bounded default for everybody has to change that first |
| [Keep the end of Codex and `agy` runs on the old path first?](steps.md#keeping-the-answer-of-a-codex-or-agy-run) | No. Whole agent logs (step 10) and the agents' reader (step 11) take effect with the switch (step 12) | Long runs work before the switch. The price is a bucket of its own for 50 MiB, and about 400 lines on the old path, without their tests, which the switch deletes |

## What exists today

These facts are from the code of `main`, in the new module tree:

| Part | Today | Source |
| --- | --- | --- |
| Guest | 16 MiB for each task, in two files. With a reader attached, a write waits. Without one, the oldest 8 MiB go. Positions count both streams together | [`tasklog`](../../../../../../../internal/modules/workloads/internal/guest/tasklog/doc.go) |
| Guest's API | `GET /v1/tasks/{id}/output` takes an `offset`, and sends one line of JSON for each piece | [`streams.go`](../../../../../../../internal/httpapi/guest/streams.go) |
| Supervisor | One file for each stream. They have no times, and nobody can tell the order between the two. It keeps the first 64 MiB of each, and drops what comes after | [`session.go`](../../../../../../../internal/modules/workloads/internal/adapters/supervisor/session.go) |
| Worker | Looks once a second, and sends parts of at most 128 KiB. A part that isn't full waits, from 1 second to over 2 minutes. A file has the size of each part | [`output_live.go`](../../../../../../../internal/modules/workloads/internal/domain/output_live.go), [`claim_output.go`](../../../../../../../internal/modules/workloads/internal/app/claim_output.go) |
| Server | Keeps the first 8 MiB and 320 parts of each stream, and 12 MiB of both. After that, it marks the stream as missing and takes no more | [`content.go`](../../../../../../../internal/modules/workloads/internal/domain/content.go) |
| Store | One bucket of 512 MiB for inputs and output together. When it's full, it refuses every write. Stored output stays forever so far | [`content.go`](../../../../../../../internal/modules/workloads/internal/adapters/nats/content.go) for NATS, [`content_sweep.go`](../../../../../../../internal/modules/workloads/internal/app/content_sweep.go) |
| `logs --follow` | Asks for each stream every 200 ms | [`logs.go`](../../../../../../../internal/modules/workloads/internal/cli/af/workload/logs/logs.go) |

**The numbers don't fit together.** The host keeps 128 MiB of an instance, and the server takes 12 MiB of that. **They also keep the wrong end.** A build that fails prints the reason last, and that's the part which the server drops. Both contradict the limit that [RFC-0019](../0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload) already has: 50 MiB for each container, and the oldest goes. About 43 instances that print as much as they may fill the whole store, and then the server can't take an input either.

**Long Codex and `agy` runs lose their final answer.** On `main`, an agent launch runs its harness as the main process of a workload ([`launch_run.go`](../../../../../../../internal/modules/agents/internal/app/launch_run.go)), and reads the stored standard output of that instance to get the result. Each harness prints its result in its own way ([`harness.go`](../../../../../../../internal/modules/agents/internal/domain/harness.go), [`output.go`](../../../../../../../internal/modules/agents/internal/domain/output.go)):

- **Claude Code** (`claude -p`) prints only its last message on standard output, and the agents layer caps that answer at 256 KiB, so it stays far below 8 MiB.
- **Codex** (`codex exec --json`) and **`agy`** (`--output-format stream-json`) print every event of the run as JSON lines on standard output, and the final answer and completion event come last.

Once a Codex or `agy` run prints more than 8 MiB on standard output, more than 12 MiB across both streams, or more than 320 parts, the server stops taking output and marks the stream `missing`. Past 64 MiB, the host drops the rest too. The agents layer then never sees the last event and fails the launch with `OutputMissing` ([`launch_state.go`](../../../../../../../internal/modules/agents/internal/domain/launch_state.go)), even after exit code 0. The workspace patch comes from the workspace disk rather than standard output. Truncated standard output never drops the run's file changes. Before people rely on Codex and `agy` for long runs, afakt has to store every byte of an agent launch's log, so that no limit deletes its transcript. [Order of work](steps.md#keeping-the-answer-of-a-codex-or-agy-run) says which steps do that.

## Scope

- **In this RFC:** the output of main processes, of startup, sidecar, and add-on containers, of commands from `exec`, and of an agent's harness in print mode.
- **Not in this RFC:** files and results, and an agent's transcript and events. A log view in the web UI and live output in the agent commands aren't either. The stream with a person's input, [`afakt.exec.v1`](../../engineering/architecture/workloads/command-execution.md#the-stream), stays as designed.
- **Another design:** the logs of afakt's own programs. [The line to telemetry](security.md#the-line-to-telemetry) says what this RFC needs from it.

## Pages

| Page | Covers |
| --- | --- |
| [The path of output](path.md) | Each kind of output, and who holds, confirms, and deletes a byte |
| [The log of a process](log-format.md) | Entries, positions, order, gaps, and the end |
| [Limits and floods](limits.md) | One table with every limit, and the trial behind some of them |
| [Reading and following](reading.md) | Routes, live output, slow readers, and commands |
| [Failures](failures.md) | The outcome of each failure, and the three systems |
| [Hostile output and secrets](security.md) | Rules for the server, rights, secrets, and the line to telemetry |
| [Retention and deletion](retention.md) | How long a log stays, and the logs of agents |
| [Proposed requirements](requirements.md) | What the design promises, with a test for each |
| [Order of work](steps.md) | The steps, and the pages that change |
