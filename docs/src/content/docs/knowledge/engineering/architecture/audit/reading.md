---
type: Architecture
title: Reading the audit log
description: The commands and API calls that answer the questions of an audit, and who may use them. Also the export and the web UI.
x-afakt-id: 01mangbt6xegyawr37dv5nsb9t
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:27:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T02:27:00Z"
tags: [afakt, audit, architecture]
sidebar: {label: Reading the log, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Reading the audit log

This page has the ways to get answers out of the log. It's for operators, and for people and agents who build the commands, the API, or the web UI. The page is a proposal, because the log has no reader yet.

## The questions as commands

| Question | Command |
| --- | --- |
| Which agent made this commit, and who had it started? | `afakt audit list --object commit:COMMIT`, then `afakt audit view RECORD` |
| What did this launch do? | `afakt audit list --launch LAUNCH` |
| Who used this secret since May? | `afakt audit list --object secret:codex-primary --event secrets.grant --since 2026-05-01` |
| Why was this refused? | `afakt audit list --launch LAUNCH --denied` |
| Which workloads connected to this site? | `afakt audit list --event network.connect --object endpoint:files.example.com` |
| What left this workload? | `afakt audit list --workload WORKLOAD --event network.connect --sum` |
| Who changed the rules last week? | `afakt audit list --event policies.update --since 7d` |
| Which version of afakt ran then? | `afakt audit list --event afakt.start --until 2026-12-01` |
| Is anything missing or changed? | `afakt audit verify` |

- **`list` shows one line for each action,** with its outcome in the same line. `--json` has the full records.
- **`view` shows one action with everything around it.** That includes the outcome, the text of the rule, and who asked for the launch, up to a person.
- **`--sum` adds up connections and bytes** for each destination.
- **An answer starts with its gaps.** If records in that time are missing, expired, or redacted, the first line says so. An empty list without that line means that nothing happened.
- **Claims have a label,** such as `gh (says the workload)`.
- **Text from a workload can contain control characters.** The commands replace them, as they do for other output.

An example:

```text
$ afakt audit view audit_record_01kd2y8m3zf5s9q7v4x6n0t1ab
network.connect  allowed  api.github.com:443
  When       2026-12-25 02:14:07 UTC, for 44.7 s
  Outcome    succeeded, closed-by-guest, 48.2 kB sent, 90.3 kB received
  Rule       row-github (version 42): permit tcp *.github.com 443
  Program    /usr/bin/gh (says the workload)
  Launch     agent_launch_01kd2y7b0hn3v8q5t2c6z4k9sf
  Asked by   person ada, with afakt agent start, 2026-12-25 02:11:30 UTC
```

## API

| Request | For |
| --- | --- |
| `GET /api/v1/audit-records` | `list`. Filters: `event`, `actor`, `launch_id`, `workload_id`, `object`, `decision`, `grant_id`, `trace_id`, `since`, and `until`. The newest come first, in pages |
| `GET /api/v1/audit-records/{id}` | `view` |
| `POST /api/v1/audit-exports` | `export`. The answer is a stream |
| `POST /api/v1/audit-verifications` | `verify`, on the server |
| `POST /api/v1/audit-records/{id}/redact` | [`redact`](storage.md#removing-the-text-of-one-record) |

There's no request that writes a record. Only an action does.

## Who may read

| Who | Read | Export | Remove a text, or change how long records stay |
| --- | --- | --- | --- |
| The operator | Yes | Yes | Yes |
| Another person, once there are more | With the permission `audit.read` | With `audit.export` | No |
| An agent | No | No | Never |

**An agent can't read the log by default.** The log shows an attacker what an operator could notice, and which sites others can use. It also has the names of other projects.

**An operator can give one agent profile the right to read.** An agent that answers alarms may need it. Like each right of an agent, it's fixed from the agent's creation on. A fixed rule keeps agents from the last column.

## Records about reading

**One query makes one record.** The event is `audit.read`. It has the filter and the number of results. Further pages of the same query don't add one. When the web UI refreshes an open view, that doesn't either.

The log is private, so the rule for [private content](events.md#what-gets-in-and-what-doesnt) applies. Somebody who wants to hide something also looks at the log first. On a normal day, that's fewer than 50 records.

**The operator can read even if the server can't write that record.** This is the one exception from [Record first](writing.md#three-orders). The log is most important when something is broken, and a full disk mustn't hide it. The answer says that this look isn't recorded, and a [gap](writing.md#gaps) follows. For everyone else, the query fails with `audit-unavailable`.

## Export

`afakt audit export --since DATE --until DATE FILE` writes an archive:

| File | Contents |
| --- | --- |
| `records.jsonl` | The records, one in each line, with the stored bytes |
| `chains.json` | The writer of each chain, its first and last number, and what has expired |
| `checkpoints.jsonl` | The checkpoints with the observer's signatures |
| `policies/` | Each version of the rules that a record refers to |

**`afakt audit verify FILE` checks an export without a server,** on any computer. With `--observer`, it takes the checkpoints from the observer itself instead of the file. [Integrity](integrity.md#when-afakt-checks) says when that matters.

| Result | Meaning | Exit code |
| --- | --- | --- |
| `verified` | Every record is there, and fits a checkpoint | 0 |
| `chain-only` | The chains are complete, but there's no checkpoint from outside | 0, with a warning |
| `gaps` | The log itself says that records are missing | 1 |
| `changed` | Something doesn't fit. The output has the first record that's wrong | 1 |

**A filtered export can't show that something is missing,** because the chain needs every record. It can only show that somebody took each record from the log unchanged. The command says that when somebody adds a filter.

## Web UI

- **A page for the log,** with the same filters as `list`. Gaps are rows of their own.
- **A tab on each launch, workload, secret, and policy,** with the records about it.
- **The view of one action** as in the preceding example, with links to the launch and to the logs of its trace.
- **The state of the log,** from the last checkpoint to the size. It also shows which supervisors are behind.

It has no button to change anything, apart from `redact` for an operator.

## Open questions

- **May an agent read the log?** Recommendation: not by default, and with a permission in its profile. A smaller choice is to let each launch read its own records. No agent has needed that so far.
