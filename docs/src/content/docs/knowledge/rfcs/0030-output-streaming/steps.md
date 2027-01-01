---
type: RFC Page
title: Order of work
description: The pull requests, smallest first, what each one removes, and the pages that change after the approval.
x-afakt-id: 01mb81t6xeehfb46sy6yf4y8hp
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, server]
sidebar: {label: Steps, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Order of work

## Steps

Each step is one pull request with at most 400 added lines of code, without generated files. Nobody has measured the sizes. A step that gets larger splits along its packages. Paths are below `internal/modules/workloads`, if they don't start with another folder.

**Steps 1 to 6 add parts that nothing uses yet. Step 7 puts them in place and deletes the old way.** `af agent logs` can come right after that one.

| Step | What it adds | Then somebody can |
| --- | --- | --- |
| 1 | The entries: types, reading, writing, checks, and a fuzz test, in `internal/domain` and `api/common` | |
| 2 | The host log: files, positions, times, joined pieces, gaps, the end, and the limit of 5 files, in `internal/adapters/supervisor` | |
| 3 | The tables `workload_logs` and `workload_log_segments` for both databases, with their rules, in `internal/store` | |
| 4 | The bucket `AFAKT_LOGS`, the larger limit of the built-in NATS, and the code for segments, in `internal/adapters/nats` and `internal/platform/events/nats` | |
| 5 | Taking entries: the worker's route with both positions, and the segment in memory with its writes. Also the limits for a container and an instance. Measures the store under load | |
| 6 | Reading with `offset`, `tail`, `since`, `maxBytes`, and `stream`: the route with its SDK, and a reader for the commands | |
| 7 | **The switch.** The supervisor writes the new log, and the worker sends it. `logs`, `run`, and the agents layer's reader of results use the new reader | Read a log with both streams in order, the newest 50 MiB of it, and the gaps. Long Codex and `agy` runs keep their final answer. `af agent logs` has all that it needs |
| 8 | `logs.keep` with `Whole`, and `OutputLimit`. The agents layer sets it | Rely on a whole log and transcript of a long agent run |
| 9 | `follow`, with the readers in the server. `logs --follow` and `run` use it | See live output within a second |
| 10 | The limits on speed, for an instance and in the server, and the limit on what the proxy has in memory | Run a loud workload beside others |
| 11 | Deletion by age and at the limit for all logs, the route for deletion, and `delete --logs` | Delete a log that has a secret |
| 12 | The logs of startup, sidecar, and add-on containers, the list of logs, and the options `-c`, `-p`, and `--instance` | Find out why a startup container failed |
| 13 | The hold of a command's client, the time after the end, and the limit for all logs in the guest | |
| 14 | `GET .../execs/{exec}/logs` and `logs --exec` | Read what a detached command prints |
| 15 | Confirmed positions in the guest | Once a guest [can connect again](failures.md#a-second-sign-in-of-the-guest), lose nothing in a short break |

- **Step 8 comes before the first step that deletes anything of an ended instance,** so that no agent's log goes by mistake. Until then, step 7 uses the newest 50 MiB for agents too. That's more than today's first 8 MiB of a stream, and keeps the end of the log.
- **Steps 13 and 14 need [step 8 of RFC-0003](../0003-workload-commands/steps.md#step-8-exec),** which brings `exec` to the server.
- **Step 12 needs containers beside the main one.** `main` runs one.
- **Until step 11, no log has an age,** as today. If the store gets full before that, the host keeps the output.
- **Steps 9 to 11 don't depend on each other.**
- **Step 7 is the largest.** It adds little, because the parts are there, and deletes a lot.
- **Each step brings its [requirements](requirements.md)** as files, with their tests.

### Keeping the answer of a Codex or `agy` run

On `main`, the server stores the first 8 MiB of a stream (12 MiB for both streams and 320 parts), and the host stores the first 64 MiB. Long Codex and `agy` runs then lose their end and fail with `OutputMissing`. Before people rely on Codex and `agy` for long runs, afakt needs these changes:

1. **Store the newest output (step 7).** Step 7 switches to the newest 50 MiB (matching approved [RFC-0019](../0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload) and approved [`workload-logs`](../../../../../requirements/command-line-tool/workload-commands/logs-command/workload-logs.yaml)) with a separate `AFAKT_LOGS` bucket, and moves the agents layer to the new reader. A `Removed` gap at the start doesn't lose the final event. Step 7 reads past `Removed` for Codex and `agy` (skipping a partial first line with `midLine`), and fails with `OutputMissing` only on `Dropped`, `NotWritten`, an `Incomplete` log, or any missing byte for `claude -p`.
2. **Store the entire agent log (step 8).** Step 8 sets `logs.keep: Whole` (up to 1 GiB) for agent launches. Long Codex and `agy` runs then store their full transcript alongside their final answer.

**Recommendation:** build this in step 7 after steps 1 to 6 (proposed). Don't add a separate step at the front. Step 8 follows right after. Steps 1 to 8 are already first in the build order, ahead of `follow`, speed limits, deletion, extra containers, and `exec` logs.

A step 0 on `main`'s old output path isn't small. Step 7 deletes almost every line of it:

- **What it changes:** host file rotation past 64 MiB in `adapters/supervisor/session.go` and `vmprovider/managedstreams.go`, and dropping the 8 and 12 MiB send caps in `app/claim_output.go`. On the server, it adds SQLite and Postgres migrations for a first-kept offset on `workload_outputs`, oldest-part eviction in `store/output_repo.go`, `domain/output_place.go`, and `app/content_output.go`, and a response header in `api/server/v1` and `httpapi/workloads` (with regenerated SDK) so `logs` still meets `workload-logs`. In `internal/modules/agents/`, `app/launch_run.go` and `domain/launch_state.go` skip removed starts for Codex and `agy`.
- **Size and limits:** about 400 added lines of production code (without generated SDK and tests). Raising the server cap from 8 MiB to RFC-0019's 50 MiB also needs `AFAKT_LOGS` (step 4) so 10 loud runs don't fill the 512 MiB `AFAKT_CONTENT` bucket and block inputs. A higher cap without oldest-first eviction still drops the tail once a run crosses it.

### Removed by the switch

Step 7 takes out the old way in the same change:

- the files `stdout` and `stderr` on the host, with their 64 MiB, and the files with the sizes of parts
- `ShortOutputPartDue`, the parts of 128 KiB, the 320 parts, and the limits of 8 and 12 MiB
- the worker's route `/v1/workload-instances/{id}/output`, and the route `/api/v1/workloads/{id}/instances/{instance}/output/{stream}`. Their schemas and SDK go too
- the tables `workload_outputs` and `workload_output_parts`, by a migration that drops them with what they have
- the output's part of `AFAKT_CONTENT`, and the states `Empty` and `Missing`

Old workloads lose their stored output, and afakt doesn't convert it.

The older tree has the same in `internal/domain/workload`, `internal/adapter`, and `internal/app/workload`, with the routes under `/starts/`. It goes with [the move to the new tree](../0018-module-layout/moving.md), and no step here changes it.

## Tests for the whole path

Step 7 brings one test with a real virtual machine on each system. A program prints numbered lines on both streams, and the test checks that each number is there once and in order. Step 9 adds a reader that breaks off, and step 10 a flood beside a second workload. A lost connection comes with step 15.

The tests end the worker, the supervisor, and the server with `SIGKILL` while the program prints. They compare the log with the program's own count.

## Pages that change after the approval

| Page | Change |
| --- | --- |
| [Command execution](../../engineering/architecture/workloads/command-execution.md) | `logs` gets lines of JSON in place of server-sent events. Logs of commands and of main processes follow this RFC. No audit record for a read |
| [The path of a command](../../engineering/architecture/workloads/command-path.md) | Who holds the output, and for how long |
| [Supervision](../../engineering/architecture/workloads/supervision.md#logs) | The format, and the files of a log |
| [VM control API](../../engineering/architecture/workloads/vm-control-api.md) | Who confirms a position, and when |
| [VM hardening](../../engineering/architecture/workloads/vm-hardening.md) | The open point about the speed of output |
| [Storage](../../engineering/architecture/workloads/storage.md#deletion-by-age) | `retention.logs`, and the logs of agents |
| [Workload instances](../../engineering/architecture/workloads/instances.md#output) | The name of the section, and the limits |
| [Workload spec](../../engineering/architecture/workloads/spec/fields.md) | `logs.keep` and `logs.limits` |
| [Agent execution](../../engineering/architecture/agents/execution.md) | `Whole`, `OutputLimit`, and deletion with the agent |
| [Runtime view](../../engineering/architecture/06-runtime-view.md), [Cross-cutting concepts](../../engineering/architecture/08-crosscutting-concepts.md#sources-of-truth) | The new store, and its limits |
| [Task log](../../terms/task-log.md) | What the guest keeps. A new term for the log of a process |

The manual changes with the code: the pages on `logs`, `run`, `exec`, `delete`, and the server's settings, and [Workload storage](../../../manual/explanation/workloads/storage.md).

## Left out

- **A view of logs in the web UI.** It needs an RFC with mockups.
- **Search in logs.** `grep` works on what `logs` prints.
- **Compression.** Text gets much smaller, but positions inside a compressed segment need more code. It can come later without a change for readers.
- **An archive of transcripts,** which would let the logs of agents have an age.
- **More than one server.** See [Following](reading.md#what-this-replaces).
