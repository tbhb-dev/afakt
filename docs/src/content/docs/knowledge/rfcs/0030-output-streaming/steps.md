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

Each step is one pull request with at most 400 added lines of code, and 1,500 with comments and data files. CI counts them in every folder, also in test files, and leaves out docs, generated files, and test data. A step that gets larger splits along its packages, apart from the switch. Paths are below `internal/modules/workloads`, if they don't start with another folder.

**Steps 1 to `11d` add parts that nothing uses yet. Step 12, the switch, connects them, and deletes the old way.** Somebody who watches a build sees it live before and after that pull request, and an agent's log is whole from the moment that it's the only copy. Build `af agent logs` after step 12.

| Step | What it adds | Then somebody can |
| --- | --- | --- |
| 1 | The entries: types, reading, writing, checks, and a fuzz test, in `internal/domain` and `api/common` | |
| 2 | The host log: files, positions, times, joined pieces, gaps, the end (but none before the mark for a command), and the limit of 5 files, in `internal/adapters/supervisor` | |
| 2a | The [count of what the Agent Client Protocol (ACP) bridge passed on](path.md#room-for-harness-events): the proxy counts it and sends `outputPassedOn`, and the host log moves its position on and writes a `PassedOn` gap. In `internal/adapters/supervisor` and the proxy's packages | |
| 3 | The tables `workload_logs` and `workload_log_segments` for both databases, with their rules, in `internal/store` | |
| 4 | The bucket `AFAKT_LOGS` with `logs_total`, its part in the [limit of the built-in NATS](limits.md#the-store-for-logs), and the code for segments, in `internal/adapters/nats` and `internal/platform/events/nats` | |
| 5 | Taking entries: the worker's route with both positions, and the segment in memory with its writes. Also the list of logs of an instance, with the [`bytes` and `storedBytes`](retention.md#the-size-of-each-log) of each run of a container (proposed). Measures the store under load | |
| 5a | The server's own `End`, [`NotStarted`](log-format.md#an-instance-that-ends-before-its-process-starts) and `WorkerLost`, in the write that ends an instance. The switch brings its first reader. In `internal/domain` and `internal/store` | |
| 5b | The [floor of free disk](limits.md#a-full-disk), with its setting. Also an alarm at the floor, at 80% or with less than 20 GiB free (proposed), and after a failed write, and the fault pages `log-store-full` and `log-disk-low` (proposed names) | |
| 5c | The [refusal of a new agent launch](limits.md#while-the-store-takes-no-logs) while the server takes no log output. Its reasons have messages. In the server, `internal/modules/agents`, and `af` | |
| `5d` | The server's limits for `Newest` logs of a [container and an instance](limits.md#one-set-of-limits), and no `Newest` output past 8 GiB in all | |
| 6 | Reading with `offset`, `tail`, `since`, `maxBytes`, and `stream`: the route with its SDK, and a reader for the commands. Also [output still to come](reading.md#output-still-to-come) | |
| 7 | The worker's sender. It reads the host log and sends its entries, with the server's position in the file. It goes on after `409`. It ends the log of a supervisor that's gone, also one that didn't leave a host log, if a process may have started. The end of an instance goes on its own, without a wait for the log. Adds the fault page `last-log-upload-stalls` (proposed name). In `internal/app` and `internal/adapters/workerapi` | |
| 8 | `follow` in the server: from the store on into memory, `Alive`, the limits for readers, and the check of the right each minute | |
| 9 | `follow` for the commands, in the reader for `logs` and `run`. After a lost connection, it connects again. It reports gaps and sets the exit status | |
| 10 | `logs.keep` with `Whole`. No limit deletes a part of such a log or ends its instance. The host makes the program wait, also on a full disk, and takes the rest after a stop, while its disk has room. Without room, the log [ends as `Incomplete`](log-format.md#a-log-that-lost-its-tail) (proposed). This step also has to find how the guest hands over the rest [while its own disk is full](limits.md#backpressure). The server refuses `Whole` from callers. The agents layer sets it | |
| 11 | The agents layer's reader of a new log, into the harness's adapter, [also past a deleted start](#keeping-the-answer-of-a-codex-or-agy-run) | |
| 11a | The [size of each agent's log](retention.md#the-size-of-each-log): on the launch's record and in `af agent result --json`, added up over the restarts of the container (proposed). Also the metric and the log line | |
| 11b | The reason `WaitingForLogStore`: from the supervisor through the worker's request to the launch's status and `af agent view` | |
| 11c | A time limit on a run that waits: its message, and a result that doesn't wait for the log | |
| `11d` | Code for the [tests of the switch](#tests-for-the-whole-path). It has a program with numbered lines and the reader that checks them, plus a store that refuses writes on demand. Also stand-ins of the new path for the unchanged tests (proposed) | |
| 12 | **The switch.** The supervisor writes the new log, and the worker sends it. `logs`, `run`, and the agents layer use the new readers. The old way goes | Read a log with both streams in order and its gaps, and follow it live. Rely on an agent's whole log, and read how large it grew. Long Codex and `agy` runs keep their final answer. `af agent logs` has all that it needs. Learn from a run why it waits or can't start |
| 13 | The limits on speed, for an instance and in the server, and the limit on what the proxy has in memory | Run a loud workload beside others |
| 14 | Deletion by age and at the limit for all `Newest` logs, the route for deletion, and `delete --logs` | Delete a log that has a secret |
| 15 | The logs of startup, sidecar, and add-on containers, and the options `-c`, `-p`, and `--instance`. Also `NotStarted` for a container that never started | Find out why a startup container failed |
| 16 | The hold of a command's client, the time after the end, and the limit for all logs in the guest | |
| 17 | `GET .../execs/{exec}/logs` and `logs --exec` | Read what a detached command prints |
| 18 | Confirmed positions in the guest | Once a guest [can connect again](failures.md#a-second-sign-in-of-the-guest), lose nothing in a short break |

- **Step 2a needs the ACP bridge of RFC 0031.** Without the bridge, there's nothing to count, and no other step waits for this one. If the bridge is there first, step 2a comes before the switch. If it comes later, step 2a comes with it, before the first run over ACP (proposed).
- **Step 10 comes before the switch,** because the new log becomes the only copy of an agent's transcript there. With a limit of 50 MiB at that moment, a long Codex or `agy` run would lose its start forever. The later limits and deletions leave `Whole` logs alone.
- **Step 11a comes before the switch,** so that the first whole logs already have their size recorded.
- **Steps 5c, 11b, and 11c come before the switch,** so that no agent waits for the store without saying so. The switch connects them.
- **Steps 8 and 9 come before the switch,** because the switch removes the looks every 200 ms of `logs --follow` and `run`.
- **The switch is one pull request.** A part of it alone would leave two ways in place, or none.
- **Steps 16 and 17 need [step 8 of RFC-0003](../0003-workload-commands/steps.md#step-8-exec),** which brings `exec` to the server.
- **Step 15 needs containers beside the main one.** `main` runs one.
- **Until step 14, no log has an age,** as today, and nothing deletes one. Before that, at a limit for all logs, the host keeps the output, and agents wait. Step 14 shouldn't wait long after the switch.
- **Steps 13 and 14 don't depend on each other.**
- **Each step brings its [requirements](requirements.md#the-step-of-each-requirement)** as files, with their tests.

### Sizes of steps 2a, 5 to `5d`, and 7 to 12

The numbers come from the lines of the nearest files on `main`, without blank lines and comments, and a guess at what the new code needs. Nobody has written the code, so each number can be far off.

| Step | Lines, about | Compared with |
| --- | --- | --- |
| 2a | 150 | Nothing on `main` passes a stream by the supervisor. The count in the proxy, one message with its schema, the branch in the supervisor, and tests |
| 5 | 390 | `output_repo.go` has 143 lines, and `content_output_test.go` 159. The route with its schema, the segment in memory, and tests. The list of logs with the two sizes of each run is about 60 of it |
| 5a | 200 | `instance_end.go` has 137, and its test 249. One more write in `workload_end_repo.go`, with the choice of the reason and a test for each way to an end |
| 5b | 150 | The disk-space check that exists has 50 lines and 29 of tests. Also the setting, the check before a segment, the alarms, and tests |
| 5c | 220 | `launch.go` in the agents layer has 126 lines, and its test 182. Also the check of the store and the disk, three reasons, their messages, and tests |
| `5d` | 200 | `output_place.go` has 48. The limits of a container and an instance, the oldest segment that goes, the stop at 8 GiB, and tests |
| 7 | 350 | `claim_output.go` has 238, and its two test files 551. The new sender has no parts and no file with their sizes |
| 8 | 350 | `content_output.go` has 173, and its test 159 |
| 9 | 350 | `logs.go` has 271, and its two test files 380. Step 6 already reads and prints |
| 10 | 380 | Not one file. A field in the spec and its refusal, and a branch each in the guest, the supervisor, the server, and the agents layer, with tests, also of a stop with each disk full |
| 11 | 250 | The reading of output in `launch_run.go` and `output.go`, and 174 lines of tests for the first one |
| 11a | 250 | `result.go` has 415 lines and `launch_repo.go` 250. The new fields need migrations for both databases and a schema. Also the copy, the metric, and tests |
| 11b | 300 | As in step 10, one fact goes through more than one part. The supervisor, the worker's request, the server, and `view` each get a test |
| 11c | 250 | `launch_state.go` has 148 lines, and its test 358. Also a field in the report of the end, the message, and the later sizes |
| `11d` | 250 | About 60 of the test on a real virtual machine, 100 of the changes in the tests that stay, and a store that refuses on demand |
| 12 | 330 | About 150 to connect the parts, 10 for the migrations, 40 in about 20 test files that stay and use the old path, and 130 for the tests of the whole path with their three long cases. Removed lines don't count |

**Steps 5 and 7 to 10 have the least room.** The switch has more room, because step `11d` has the helpers and stand-ins of its tests. If the switch still comes out over 400, more of it moves into the steps before. Step 10 can split into the host's part and the server's.

### Keeping the answer of a Codex or `agy` run

On `main`, the server stores the first 8 MiB of a stream (12 MiB for both streams and 320 parts), and the host stores the first 64 MiB. Long Codex and `agy` runs then lose their end and fail with `OutputMissing`. The switch ends that, with the two steps before it:

1. **The whole log (step 10).** Here, the agents layer sets `logs.keep: Whole`, without a cap. No limit deletes the start of a run, which is the only copy of its transcript.
2. **The agents' reader (step 11).** It reads a log to its end, and waits while the log is `Open`. For Codex and `agy`, it reads on past a gap `Deleted`, which only a person's deletion makes, and after one with `midLine` from the next whole line. A launch fails with `OutputMissing` on `Dropped`, `NotWritten`, a damaged segment, or an `Incomplete` log, and with `claude -p` on each missing byte. A `Whole` log doesn't get a `Removed` gap.
3. **The switch (step 12)** puts both to work, with a separate `AFAKT_LOGS` bucket.

**This comes with the switch,** without a step at the front. Until the switch merges, long runs keep failing. Steps 8 and 9 are in front of it, although these runs don't need them.

A step 0 on `main`'s old output path isn't small. The switch deletes almost every line of it:

- **What it changes:** host file rotation past 64 MiB in `adapters/supervisor/session.go` and `vmprovider/managedstreams.go`, and dropping the 8 and 12 MiB send caps in `app/claim_output.go`. On the server, it adds SQLite and Postgres migrations for a first-kept offset on `workload_outputs`, oldest-part eviction in `store/output_repo.go`, `domain/output_place.go`, and `app/content_output.go`, and a response header in `api/server/v1` and `httpapi/workloads` (with regenerated SDK) so `logs` still meets `workload-logs`. In `internal/modules/agents/`, `app/launch_run.go` and `domain/launch_state.go` skip removed starts for Codex and `agy`.
- **Size and limits:** about 400 added lines of production code (without generated SDK and tests), so more than one pull request with its tests. Raising the server cap from 8 MiB to RFC-0019's 50 MiB also needs `AFAKT_LOGS` (step 4) so 10 loud runs don't fill the 512 MiB `AFAKT_CONTENT` bucket and block inputs. A higher cap without oldest-first eviction still drops the tail once a run crosses it.

### Removed by the switch

The switch takes out the old way in the same change:

- the files `stdout` and `stderr` on the host, with their 64 MiB, and the files with the sizes of parts
- `ShortOutputPartDue`, the parts of 128 KiB, the 320 parts, and the limits of 8 and 12 MiB
- the worker's route `/v1/workload-instances/{id}/output`, and the route `/api/v1/workloads/{id}/instances/{instance}/output/{stream}`. Their schemas and SDK go too
- the tables `workload_outputs` and `workload_output_parts`, by a migration that drops them with what they have
- the output's part of `AFAKT_CONTENT`, and the states `Empty` and `Missing`

Old workloads lose their stored output, and afakt doesn't convert it.

The older tree has the same in `internal/domain/workload`, `internal/adapter`, and `internal/app/workload`, with the routes under `/starts/`. It goes with [the move to the new tree](../0018-module-layout/moving.md), and no step here changes it.

## Tests for the whole path

The switch brings one test with a real virtual machine on each system. A program prints numbered lines on both streams, and the test follows them and checks that each number is there once and in order, also for a reader that breaks off. Step 13 adds a flood beside a second workload. A lost connection comes with step 18.

The tests end the worker, the supervisor, and the server with `SIGKILL` while the program prints. They compare the log with the program's own count.

The switch's tests also cover three long cases:

- **A run that prints 2 GiB.** The log has each byte once.
- **A store that refuses writes for a long time,** such as an hour (proposed), while the run prints more than the host's log holds. The run waits and says why. Once the store takes writes again, the log has each byte once.
- **A run that a time limit ends while it waits for the store.** It ends as `TimedOut`. Once the store takes writes again, the log has each byte that the program wrote. The worker's disk has room during the whole test.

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
| [Agent execution](../../engineering/architecture/agents/execution.md) | `Whole`, deletion with the agent, the refusal at admission, and the size of the log in a launch's result |
| [States of a launch](../../engineering/architecture/agents/spec/states.md) | The reasons `WaitingForLogStore`, `LogStoreFull`, `LogDiskLow`, and `LogStoreUnavailable`, and the message at a time limit |
| [Limits of a workload](../0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload) in RFC-0019 | The approved limit of 50 MiB for each container holds for `Newest` logs only. Agents' logs have no cap. This changes later |
| [Runtime view](../../engineering/architecture/06-runtime-view.md), [Cross-cutting concepts](../../engineering/architecture/08-crosscutting-concepts.md#sources-of-truth) | The new store, and its limits |
| [Task log](../../terms/task-log.md) | What the guest keeps. A new term for the log of a process |

The manual changes with the code: the pages on `logs`, `run`, `exec`, `delete`, and the server's settings, and [Workload storage](../../../manual/explanation/workloads/storage.md). The pages on `agent result` get the sizes, and those on the agent commands get the refusal and the wait.

## Left out

- **A view of logs in the web UI.** It needs an RFC with mockups.
- **Search in logs.** `grep` works on what `logs` prints.
- **Compression.** Text gets much smaller, but positions inside a compressed segment need more code. It can come later without a change for readers.
- **An archive of transcripts,** which would let the logs of agents have an age.
- **More than one server.** See [Following](reading.md#what-this-replaces).
