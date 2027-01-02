---
description: Concepts that apply across afakt's building blocks.
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-25T04:30:10Z"
status: draft
updated: "2026-12-30"
tags: [afakt, architecture]
title: Cross-cutting concepts
type: Architecture Overview
sidebar: {order: 8}
---

# 8. Cross-cutting concepts

The [threat model](../security/threat-model/index.md) covers who attacks afakt and how. The [security controls](../security/controls/index.md) say which control answers each threat. Both describe what the code does, and these pages describe the design.

## Interfaces and adapters

An interface to the outside belongs to the code that calls it, and adapters supply the code behind it. Application code reaches these through its interfaces and no other way: stores, Temporal, NATS, the secret store, the VM providers, and the forge.

- **Use cases:** a use case in `internal/app/<area>` declares the interfaces that it calls. The values and errors in them come from `internal/domain/<area>`, which has only entities, values, errors, and pure rules.
- **Adapters:** an adapter may declare a narrow interface beside itself if it's the only caller, and if no decision of a use case sits between it and the supplier. A callback of a protocol that only one adapter uses stays in that adapter.
- **Drivers:** a driver's contract in `internal/driver/<concern>` describes a resource of the operating system. A small job there has functions and no interface.
- **Contract suites:** every adapter of an interface passes the same suite. The suite may declare the operations that it tests.

Independent adapters never import each other. When one adapter needs another's work, an interface sits between them and a composition root wires the two. An adapter may consist of more than one package, such as the two databases and the records that they share. `.go-arch-lint.yml` lists each import between such packages.

## Sources of truth

| Owner | Truth |
| --- | --- |
| Database | Fenced and queryable state: agents, tasks, conversations, launches, sessions, workloads and their instances, snapshots, secrets metadata, alarms, idempotency keys, and the outbox. Also the [audit log](audit/index.md). |
| Temporal | Timers and turn order for workflows on the server. The database holds placement, and workers get their assignments from the server. |
| JetStream streams | Session transcripts and the event stream. |
| JetStream object store | The server opens `AFAKT_CONTENT` for workload inputs, outputs, and end records. Its owner can upload an input of up to 8 MiB through the API, and a worker can fetch the input and send the output of an instance that it has claimed. Neither workloads nor workers use this yet. The bucket holds up to 512 MiB in files. It never expires objects by itself, and a full one refuses new writes. For each object, the database keeps a record, and a write counts only once that record says `available`. Every five minutes, the server with the database lock deletes content that wasn't completed within five minutes, and what nothing has referred to for 24 hours. Content that a workload refers to stays. The sweep also removes what failed writes left without a record, once it's over an hour old. Because it purges messages directly, a full bucket gets its room back. The planned [archives of workspace files](workspaces/contents.md#the-archive-of-the-files) have up to 256 MiB each, and the limit grows for them. The design also calls for prompts and session archives. [Artifacts](artifacts/storage.md) are to get a store of their own. |
| JetStream key-value store | The connection registry. |
| Open Container Initiative (OCI) artifacts | Disk bytes. The database records the digest of each, and a worker attaches a recorded digest, never a tag. |
| Secret store | Secret values. |
| Repository files | Alarm, fault, and error definitions. |

A copy that disagrees with its owner is wrong.

## Records and events

- **Events.** A change and its event commit in one transaction, and readers get the event through NATS. The [events architecture](events/index.md) has the details, and the [events standard](../../../../../rules/engineering/events.yaml) has the rules.
- **State machines.** Each stateful record has a `state` column with a `CHECK` constraint, and history tables record `from_state` and `to_state`. A guarded update refuses a change from a state the record has left.
- **Records in files.** Where a record in a file allows a step, the order is: write, sync the file, rename into place, sync the folder. Only then comes the step, and if any of the four fails, it doesn't happen. `internal/support/atomicfile` does this. A record that's missing, damaged, or contradicts another one is no evidence. It blocks new work, and its path goes into the log. A worker's [records of a workload from the server](06-runtime-view.md#restarts) follow this.
- **Content.** The API server writes prompts and inputs to the object store before the record that references them commits.
- **Retention.** afakt keeps a task or a conversation, with its launches and transcripts, until somebody deletes it (proposed). The disks of its workload [go by age](workloads/storage.md#deletion-by-age). afakt keeps alarm occurrences without a limit. Idempotency keys last 24 hours, except for the one that created a task or a conversation (proposed), and records of model requests and tool calls last 30 days. The proposal for [audit records](audit/storage.md#how-long-records-stay) is 90 days for what supervisors write, and a year for the rest. Cleanup runs as Temporal schedules.

## Audit

The [audit log](audit/index.md) says who did what and which rule allowed it. Its records are events in a [public schema](audit/record.md), so that other tools can read them. Whatever gives access waits for its record, and whatever takes access away never does. Each answer from the log says [which writers have reported, and up to when](audit/reading.md#coverage).

## Leases and fencing

Every writer that could keep running after its authority ends has a number that a newer writer raises.

| Fence | Guards |
| --- | --- |
| Session owner epoch and owner lease | Which server's session owner may append to a transcript and control the session. |
| Writer epoch | Which attached client may send writer actions. |
| Instance number of a workload | Writes and reports from an instance that has ended or isn't the current one. |
| A worker's run | At the supervisor, an older worker program of the same worker. |
| A worker's run and report sequence | An older report of the same worker. |
| A worker's run and reservation number | The claim of a reserved instance, and then its output, outcomes, and end. |
| A worker's control number | Which claims and stops a report covers. |
| Connection generation (proposed) | An older copy of a worker-server connection or supervisor-server connection. Compare-and-set in the connection registry. |

Transcript appends also include the expected last sequence of the session's subject and a message ID made from the session, the owner epoch and a counter, so a retried append can't duplicate or reorder.

## Identifiers

- The API shows TypeIDs: a prefix for the entity, then a 26-character base32 suffix. A path takes the suffix, with or without its prefix, and a wrong prefix returns `404 id-prefix-mismatch`.
- PostgreSQL stores UUIDv7 and SQLite stores TypeID text. Lists page newest first by ID.
- Temporal workflow IDs derive from the resource, such as `agent-launch/<id>`. At most one workflow is open for each ID. After a failed one, the server can start another, which goes on from the records in the database.
- Identifiers are stable for life and never reused. A retired identifier keeps its record, except after the deletion of a task or a conversation (proposed). That also removes the records of its launches and sessions. Their IDs stay in audit entries and events, and in alarm occurrences.

## Idempotency and concurrency

- An instance's request key belongs to its project and to one of two namespaces, `api` or `internal`. A worker's messages about an instance are safe to repeat. A repeated claim gets its first receipt. Sending a refusal again doesn't change anything. The first outcome and the first end stay, and so does the mark of a stop.
- A change of an instance that has a worker locks the worker, then the workload, then the instance, then what depends on the instance. A change with more than one workload locks them in the order of their IDs.
- A mutating request may include an `Idempotency-Key`, which afakt keeps for 24 hours. It keeps the key that created a task or a conversation as long as that exists (proposed). A repeat returns the first result.
- Resources have a `metadata.generation` behind their `ETag`. `PATCH`, `DELETE`, and verbs on spec-bearing resources need `If-Match`: a missing header returns 428, and a stale one returns `412 revision-mismatch`. `main` uses that code too. `PATCH` takes JSON Patch.
- Transcript appends are idempotent, and the guest fills an incomplete workspace again on an empty disk, so retries are safe.

## Configuration

The [configuration standard](../../../../../rules/engineering/configuration.yaml) sets the rules this section applies.

afakt's configuration comes in kinds: process config, secrets, per-agent config from profiles pinned in the agent spec, and records and repository files. Whether afakt adopts live flags as a fifth kind is open.

Process config loads in layers, and each layer overrides the one before it. The layers, in order, are schema defaults, the system file, the user file, `.afakt/config.toml`, the repository-local file, the worktree file, the environment, and flags.

- A flag the user didn't set doesn't count, and the loader reads the environment through registered names alone.
- The loader records where each value came from.
- The loader refuses a committed file that contains a secret.

## Errors

The [errors and exit codes standard](../../../../../rules/engineering/errors-and-exit-codes.yaml) sets the shared exit codes.

- **API errors** are Request for Comments (RFC) 9457 problem documents with a stable `code`, the `traceID` and a list of field errors.
- **Command-line tool errors** have types, and each exit code has one meaning across commands: success, failure, interruption, a write a check refused, missing credentials, and a write whose target changed. `workload exec` and `workload shell` pass the remote command's status through. Which codes they use for afakt's own failures is open.
- **Definitions.** Every error, fault, and alarm has a definition in the repository with a stable ID, and a catalog generated from them.

## Faults, alarms, and authority

| Kind | Meaning |
| --- | --- |
| [Fault](../../terms/fault.md) | A known failure condition. It can be harmful even when detection or automatic handling is missing. |
| Alarm | Needs a responder in time. Its chain of responders ends with the operator. |
| Alert | For awareness. It has no responder, and it doesn't need an acknowledgement. |
| Refusal | A limit or interlock holding as designed. |

Every automatic or agent action has an authority level: `act-alone`, `act-then-tell`, `act-immediately` (for a commanded stop), `ask-first` or `reserved` (the operator alone). Where two levels apply to one act, the stricter one applies. A stop or containment never waits for an answer, and afakt records every action as an event on its occurrence.

## Observability

The [observability architecture](observability/index.md) has the details, and the [observability standard](../../../../../rules/engineering/observability.yaml) sets the rules this section applies.

- **Traces.** One W3C trace ID follows a request through the API, workflows, gateways and the supervisor, and the API returns it as `Afakt-Trace-Id`.
- **Telemetry.** Harnesses send OpenTelemetry data to the worker's endpoint, which stamps the workload's identity. The server adds the launch and its agent from its own records. Telemetry is product data in every mode. Hosted mode exports it to the operator's stack. The design proposes running an OpenTelemetry Collector inside the server.
- **Health.** The API serves `GET /api/v1/health`. Detectors read logs, traces and metrics, and agent responders query them through the API.
- **Measures.** A measure tracks whether a part of afakt does its work. It starts an investigation and never changes behavior by itself. Each measure has a counter-measure.

## Naming

The names in the API follow [the conventions of the Kubernetes API](https://github.com/kubernetes/community/blob/48e09ee386966b817f332c6299ff524be475b277/contributors/devel/sig-architecture/api-conventions.md):

- **Fields are in `camelCase`,** and an initialism has the same case throughout: `workloadID` and `appID`, but `llmProfile` at the start of a name.
- **A value from a fixed list starts with a capital letter,** such as `Never`, `OnFailure`, and `TimedOut`. An initialism is in capitals, as in `ACP`. This also goes for types, phases, reasons, and the codes of errors.
- **Names from elsewhere don't change.** Examples are the harnesses `claude`, `codex`, and `agy`, the names of programs, and the architectures `amd64` and `arm64`.
- **The prefix of an ID stays in lowercase,** because it's a part of the ID and no value of a list.

Database columns are `snake_case`. A name whose unit isn't clear ends with the unit: `Ms`, `Seconds`, or `Days` for durations, `Bytes` for sizes, and `USDMicros` for money. Instants end with `At`, or `Until` for the end of a period. A column has the same ending in `snake_case`, such as `_bytes`. Alarm IDs start with their subject, such as `launch-stuck`.

## Versioning

- Each [report](workloads/scheduling.md#reports) of a worker has the worker's version. The server assigns new work only to workers at its own version, and running workloads go on.
- Running workload supervisors keep their build until their workload ends.
- A new server version [replaces open Workload workflows](workloads/scheduling.md#updates). For the other workflows, CI replays recorded histories against each build.
- Database migrations move forward and never roll back.

## Evidence for shared command kinds

The historical snapshot below accompanied the [draft on shared command kinds](../../rfcs/0028-command-kinds/index.md). Its source is [the original draft in PR 3442](https://github.com/tbhb-dev/afakt/pull/3442/commits/eaecb144b8c83c04c6891fef11d80545ec7b9815), whose parent commit is `6a8f87d24`.

### afakt command families

The original inspection looked at `internal/cmd/`, `internal/modules/`, and the command pages, and used [RFC 0003](../../rfcs/0003-workload-commands/index.md) and [RFC 0026](../../rfcs/0026-agent-commands/index.md) for proposed commands.

| Kind | Examples inspected | Differences recorded |
| --- | --- | --- |
| `list` | Workloads, workers, worker tokens, agent runs, and `af kb query` | The newer workload command used a 30-row default, a cap of 100, and `--after`. Worker lists used 30 and sliced locally without the cap. The agent proposal used 20. The legacy workload command offered `-q` for IDs. |
| `view` | Workloads, secrets, agent runs, and config | Config used `show` in a stub. The legacy workload command hid the command line behind `--show-command`. The draft secret view listed only `--json`. |
| `create` | Workloads, secrets, LLM profiles, and worker tokens | Some writes defaulted to JSON in agent mode. Text ranged from a bare ID to a block to paste. Some commands printed a sentence. Preview and retry support varied. |
| `update` and state changes | Secret update and rotation, worker `label`, `cordon`, `uncordon`, and `join` | The secret drafts offered previews and JSON. Worker state changes lacked both. Join could prompt and used `--yes`. |
| `delete` | Workloads, worker tokens, workers, secrets, and agent runs | Workers used `remove`. Its preview reported a blocked removal with exit `0`. The worker token command returned `1`. Legacy workload delete lacked a preview. |
| `stop` | Workloads and agent runs | Workload stop ignored `--json` for its result. The agent proposal returned `0` if the run had already ended. |
| Attached execution | Workload run, exec, shell, and attach | Legacy exec and shell used `1` for afakt failures, while the workload proposal specified `125`. The newer run lacked `-t` and `--rm` in the inspected snapshot. |
| Async submission | Agent run | The inspected command defaulted to JSON in agent mode, without an agent ID, a wait hint, or a retry. The agent proposal used a bare launch ID by default, an idempotency key, and a wait hint. |
| `logs` | Workloads and agent runs | Workload logs were unbounded and offered `--follow`. The agent proposal defined one bounded read with `--tail`, `--offset`, `--max-bytes`, and `--json`. |
| `events` and `wait` | Agent proposals | Events used cursors and bounded reads. Wait accepted 1 to 100 IDs. It offered `--any` and `--timeout` and could report states on a failed exit. |
| `result` and `diff` | Agent runs and a planned workload diff | Agent result split streams in text and exited `0` only on success. The snapshot lacked the proposed diff. |
| `check` | Knowledge base, pull requests, config, and installer | Knowledge base and pull request checks used different hook flags. The installer returned `100` when an update was available. |

### Other command-line tools

The original comparison inspected help for Docker 29.9.0 and GitHub's `gh` 2.103.3, including the exit codes for `gh`. It also used the Kubernetes command reference. [Docker command reference](https://docs.docker.com/reference/cli/docker/), [GitHub command manual](https://cli.github.com/manual/), and [Kubernetes command reference](https://kubernetes.io/docs/reference/kubectl/generated/)

| Tool | What the inspection found | Relevance to afakt |
| --- | --- | --- |
| Docker | Management groups share `ls`, filters, `--format`, `--quiet`, and `--no-trunc`. Logs offer `--tail` and `--follow`, with a default tail of all lines. Events stream by default. Remove takes `--force`. Stop offers signal and timeout controls. | Workloads already use Docker's execution verbs. Bounded snapshots and fixed JSON schemas serve agents with smaller reads than unbounded logs or default event streams. |
| Kubernetes | `kubectl` uses verb-first commands, selectors, output formats, chunking, and separate client and server dry runs. Logs offer line and byte limits and `--follow`. Events offer `--watch`. | Shared flags, server validation, and separate names for following logs and watching state let callers reuse the same options across groups. |
| GitHub (`gh`) | `gh` repeats `list`, `view`, `create`, and `delete` across groups. It uses a default list limit of 30, named filters, and exit classes `0`, `1`, `2`, and `4`. JSON takes caller-selected fields. Previewing a new pull request can still push Git changes. | The recurring verbs and shared exit classes are useful precedents. In afakt, a preview doesn't write. Each command defines its JSON schema. |

The original draft cites source and help inspection. It doesn't report trials with a live afakt server or agent sessions.
