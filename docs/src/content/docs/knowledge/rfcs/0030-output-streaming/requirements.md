---
type: RFC Page
title: Proposed requirements
description: What the design promises, as requirements with their conditions and tests. They become files with the code of their step.
x-afakt-id: 01mb81t6x0ean96mw207zghawg
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, server]
sidebar: {label: Requirements, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Proposed requirements

Each row becomes a file in `docs/src/requirements/`, with the status `draft` and with the code of [its step](#the-step-of-each-requirement). The words in bold are the fields of `x-afakt-ears`, and the third column goes into `shall`. The last column goes into `x-afakt-verification`, with the method `test`.

## For the server

Here, `system` is the server. These come from the needs [`see-whats-going-on`](../../../../../needs/see-whats-going-on.yaml) and [`trust-finished-work`](../../../../../needs/trust-finished-work.yaml), and the last five from [`unattended-without-risk`](../../../../../needs/unattended-without-risk.yaml).

| File in `server/` | Condition | What the server does | Shown by |
| --- | --- | --- | --- |
| `log-complete-if-whole.yaml` | **If** a part of a process's output never arrived | show its log as `Incomplete` | Each [failure](failures.md#outcomes) that loses a byte, and a guest that reports a wrong size. After a stop and after an exit without output, the log is `Complete` |
| `log-gap-marked.yaml` | **When** an answer gets to a part that's gone | put an entry there with the position, the size, and the reason | A log over its limit, a full disk, and a deletion. The bytes on both sides have their right positions. A read that ends `Waiting` behind a gap keeps `missing` true |
| `log-end-if-never-started.yaml` | **When** an instance ends before a process of it can have started | end each of its logs as `Complete`, with no bytes | An image that doesn't exist, a stop before a claim, and a boot that fails. A follower gets the end, and `run` returns the instance's failure |
| `log-read-bounded.yaml` | **When** a reader sets a limit in lines or bytes | give at most that much, and the position where the next read starts | Reads in steps of 1, 1,000, and 65,536 bytes give the same whole |
| `log-goes-on-after-restart.yaml` | **When** the server starts again after a crash | go on with each log, and have each byte once | `SIGKILL` at 20 random moments while a program prints numbers |
| `log-follow-resumes.yaml` | **When** a reader comes back with its position | send each later byte once and in order | 100 breaks at random moments, two of them during a restart of the server |
| `log-shown-soon.yaml` | **While** a reader follows a log and no older output waits | show new output within 1 second | A program prints the time once a second for 10 minutes, on each of the three systems |
| `log-after-delete.yaml` | **When** somebody has deleted a workload without its logs | give its logs until their time is over | A `Newest` log and a `Whole` log, before and after a `delete`, and after 30 days, when only the `Whole` log still exists |
| `log-agent-whole.yaml` | **While** the task or the conversation of a launch exists | keep each byte of the launch's log, from the first one, with no cap, apart from what a crash, or a stop while the worker's disk is full, costs | A run that prints 2 GiB, past the old limits, one whose container restarts 11 times, and one that stops while only the guest's disk is full. Then a store that's 95% full, and 31 days later. The instance doesn't end because of the log |
| `log-agent-size.yaml` | **When** the log of an agent's launch has ended | record how large it grew, and keep that after a deletion of the log | `af agent result --json` before and after a deletion, and the metric. Both sizes match the program's count and the store's. After restarts of the container, they add up its runs (proposed) |
| `log-agent-refused.yaml` | **While** the server takes no log output | refuse each new agent launch, with a reason for the cause and a message that says what to do | A full store, then a disk under the floor, and then a store that fails for another cause. A launch gets the reason, and nothing runs. A workload that isn't an agent's run starts. With room again, a launch starts |
| `log-agent-waiting.yaml` | **While** an agent's run waits for the store for logs | say so in the launch's status | A full store, and a run that prints 100 MiB. The status and `af agent view` have the reason, and a run that doesn't print doesn't have it. With room again, the reason goes |
| `log-agent-timed-out-waiting.yaml` | **When** a time limit ends an agent's run that waits for the store for logs | end the launch as `TimedOut`, with a message that says that it waited | The same run with a limit of 1 minute. The launch ends while the store is full, and its log is `Open`. With room in the store again, the log has each byte. The worker's disk has room during the whole test |
| `log-disk-floor.yaml` | **While** the disk of the built-in NATS has less than `logs_disk_free` free | take no output, and go on with inputs and ends of instances | A disk filled to under the floor, and then freed. Meanwhile, a read without `follow` has `more` true. Afterward, each agent's log has each byte once |
| `log-slow-reader-alone.yaml` | **If** a reader stops taking output | go on with the program and with each other reader | 31 readers stand still and one reads. The memory of the server doesn't grow |
| `log-flood-other-work.yaml` | **While** workloads print as much as they can | take inputs and ends of instances, and deliver change events within 1 second | 20 workloads flood for 10 minutes |
| `log-deleted-for-good.yaml` | **When** a person deletes logs | answer no more reads of them at once, and delete their bytes within 5 minutes | A search for a marked value in the store and the host's files |
| `log-content-stays.yaml` | **While** it handles process output | keep that out of its own logs, errors, events, audit records, metrics, and workflows | A search for marked values after each route and each error |
| `log-reader-allowed.yaml` | **If** a caller may not read a workload's logs | refuse the read, and end one that's under way within 1 minute | Each route, and a right that goes away while somebody follows |

## For the worker and the supervisor

| File | Condition | What it does | Shown by |
| --- | --- | --- | --- |
| `worker/log-goes-on-after-restart.yaml` | **When** the worker starts again while a workload runs | the worker: send the output from the server's position on | `SIGKILL` for the worker at 20 random moments. The log has each byte once |
| `worker/log-after-supervisor-crash.yaml` | **When** the supervisor has crashed | the worker: send everything that's in the host's files, and then the end | The last line in the file is only half there |
| `supervisor/log-server-away.yaml` | **While** the server takes no output | the supervisor: keep at least the newest 40 MiB of each log, and let a program with `Newest` run on | The server is off for an hour, and a program prints 200 MiB. Then the log has a gap and the newest part |
| `supervisor/log-agent-waits.yaml` | **While** the log of an agent's launch is full on the host | the supervisor: let the program wait | The same with `Whole`. The log has no gap |
| `supervisor/log-agent-rest-kept.yaml` | **When** somebody or a time limit stops an agent's run while its log is full on the host, and the worker's disk has room for the rest | the supervisor: take the rest into the log | A time limit that ends a waiting program. After the server is back, the log has each byte that the program wrote. With a disk that's full until the time of the stop is over, the log ends `Incomplete` with `SupervisorLost` (proposed), and a follower's read ends with `missing` true |
| `supervisor/log-flood-slows-program.yaml` | **While** a program prints more than its speed allows | the supervisor: slow down this program only | A flood beside a second workload, and beside an `exec` in the same one. Both answer as before |
| `supervisor/log-disk-full.yaml` | **If** the host's disk is full | the supervisor: let a program with `Newest` run on and record the size of what's missing, and let one with `Whole` wait | A full disk that gets room again, with one log of each kind. The `Whole` one has no gap |

## For the guest

| File | Condition | What the guest does | Shown by |
| --- | --- | --- | --- |
| `workload/exec-output-kept.yaml` | **While** nobody reads the output of a command | keep at least the newest 8 MiB, and let the command run on | A detached command prints 100 MiB. `logs --exec` shows a gap with the exact size, and then the end |
| `workload/exec-output-after-end.yaml` | **When** a command has ended | keep its log for 10 minutes after the host has read the exit status | `logs --exec` after 9 and after 11 minutes |

## For the commands

| File in `command-line-tool/workload-commands/logs-command/` | Condition | What `logs` does | Shown by |
| --- | --- | --- | --- |
| `logs-missing-part.yaml` | **If** a part of what the person asked for is missing | print the rest, say on standard error what's missing and from which stream, and return 1 | A gap in the middle, one at the start, and one before the last 200 lines, which doesn't count |
| `logs-broken-answer.yaml` | **If** an answer ends without its last line | connect again with its position | A server that closes the connection after each byte of an answer |
| `logs-earlier-instance.yaml` | **Where** a person gives `--instance` | print the log of that instance | Each of two instances, with its own text |

## The step of each requirement

Steps 1 to `11d` [add parts that nothing uses](steps.md#steps), so no requirement holds before the switch. A case in a test that needs a later step comes with that step.

| [Step](steps.md#steps) | Requirements |
| --- | --- |
| 12, the switch | Each one that isn't named below, such as `log-agent-whole`, `log-follow-resumes`, and `log-shown-soon` |
| 13, limits on speed | `log-flood-other-work`, `supervisor/log-flood-slows-program` |
| 14, deletion | `log-after-delete`, `log-deleted-for-good` |
| 15, more containers | `logs-earlier-instance` |
| 17, logs of commands | `workload/exec-output-kept`, `workload/exec-output-after-end` |

## Requirements that exist

| Requirement | Status | How the design meets it |
| --- | --- | --- |
| [`workload-logs`](../../../../../requirements/command-line-tool/workload-commands/logs-command/workload-logs.yaml) | Approved | The command prints everything that's kept. After a deletion of the oldest part, it prints the rest and says so. The host's file has each line before a follower sees it, and stays after a `SIGKILL` of the supervisor |
| [`exec-lost-output`](../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-lost-output.yaml), [`run-lost-output`](../../../../../requirements/command-line-tool/workload-commands/run-command/run-lost-output.yaml) | Approved | A gap has the size for each stream. After a break, the command goes on from its position |
| [`exec-pipe-bytes`](../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-pipe-bytes.yaml) | Approved | Base64 up to the command, and the bytes behind it |
| [`exec-disconnect`](../../../../../requirements/supervisor/exec-disconnect.yaml) | Approved | The hold of a lost client ends after 30 seconds, and the command goes on |
| [`control-sequences`](../../../../../requirements/command-line-tool/workload-commands/control-sequences.yaml) | Approved | The filter stays in the commands, [with its state](security.md#output-is-hostile) |
| [`earlier-output-readable`](../../../../../requirements/server/earlier-output-readable.yaml) | Draft | `--instance`, and a time for each instance |
| [`agent-output`](../../../../../requirements/command-line-tool/agent-commands/agent-output.yaml), [`agent-control-sequences`](../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml) | Draft | Each entry has its stream |
| [`output-until-stored`](../../../../../requirements/worker/output-until-stored.yaml) | Draft | Doesn't change. It's about the disk with files |
| [`audit-no-content`](../../../../../requirements/audit-no-content.yaml) | Draft | No record has output |
