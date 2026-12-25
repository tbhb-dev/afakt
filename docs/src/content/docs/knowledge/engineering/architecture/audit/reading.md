---
type: Architecture
title: Reading the audit log
description: The commands and API calls that answer the questions of an audit, and how each answer says what it covers. Also who may read the log, and how to export and check it.
x-afakt-id: 01mangbt6xegyawr37dv5nsb9t
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:39:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T03:39:33Z"
tags: [afakt, audit, architecture]
sidebar: {label: Reading the log, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Reading the audit log

This page has the ways to get answers out of the log. It's for operators, and for people and agents who build the commands or the API. The page is a proposal, because the log has no reader yet.

## Coverage

**An empty answer can mean that nobody did anything, or that the server doesn't know yet.** These two must never look the same. A supervisor writes to its own computer first, so the server can be missing the latest records of a workload. For that reason, each answer starts with its **coverage**. It says which writers have reported, and up to when.

For each writer, a time is in one of four states:

| State | Meaning | Comes from |
| --- | --- | --- |
| `known` | The server has every record from this time. An empty result means that nothing happened | The writer's latest [checkpoint](integrity.md#checkpoints), or the end of its chain. For the server, it's the present |
| `pending` | The writer may have records that the server doesn't have yet | The time after the latest checkpoint of a chain that hasn't ended |
| `unknown` | Records are missing, and may never come | An [`audit.gap`](writing.md#gaps), or a time before the log existed |
| `expired` | The records were there, and are too old now | The newest [`audit.expire`](storage.md#expiry) |

- **Every writer counts that could have a record in the answer.** With `--workload`, that's the workload's supervisor and the server. Without a filter, it's every chain from that time.
- **A supervisor that has never reported counts too,** because the server knows its chain from the certificate.
- **A quiet supervisor still sends a checkpoint every minute.** With that, the server knows that there was nothing. For a running workload, the last minute can always be `pending`.

An operator asks about a workload whose computer lost its network at 02:14:

```text
$ afakt audit list --workload api-fix --event network.connect --since 02:00
Known until 02:14:03 UTC. 1 of 2 writers hasn't reported since then:
  workload api-fix  pending

No matching records until 02:14:03.
```

Later, the network is back:

```text
$ afakt audit list --workload api-fix --event network.connect --since 02:00 --until 02:30
Known for the whole time, from 2 writers.

02:16:40  allowed  files.example.com:443  120 kB sent  launch agent_launch_01kd2y…
```

With `--json`, the answer is one object, so a script can't take the records without the coverage. It lists each writer that isn't known for the whole time, and has the number of the others:

```json
{
  "coverage": {
    "known_until": "2026-12-25T02:14:03Z",
    "known_writers": 1,
    "other_writers": [
      {
        "chain_id": "audit_chain_01kd2y7c1xe8r4m2j9w5p3h6dg",
        "workload_id": "workload_01kd2y7a6fj1d4s8g3m9p5c2rt",
        "known_until": "2026-12-25T02:14:03Z",
        "times": [{"state": "pending", "from": "2026-12-25T02:14:03Z"}]
      }
    ]
  },
  "records": []
}
```

`view`, `export`, and `verify` have the same object.

## The questions as commands

| Question | Command |
| --- | --- |
| Which launch pushed this commit, who asked for it, and with which credential? | `afakt audit list --object commit:COMMIT`, then `afakt audit view RECORD` |
| What did this launch do? | `afakt audit list --launch LAUNCH` |
| Which launches could use this secret since May, and which did? | `afakt audit list --object secret:codex-primary --event secrets.grant --since 2026-05-01` |
| Why was this refused? | `afakt audit list --launch LAUNCH --refused`, then `afakt audit view RECORD` |
| Which workloads connected to this site? | `afakt audit list --object endpoint:files.example.com` |
| What left this workload last night? | `afakt audit list --workload WORKLOAD --event 'network.*' --since 20:00 --until 08:00 --sum` |
| Who changed the rules last week? | `afakt audit list --event policies.update --since 7d` |
| Which version of afakt ran then? | `afakt audit list --event afakt.start --until 2026-12-01` |
| Is anything missing or changed? | `afakt audit verify` |

- **`list` shows one line for each action,** with its outcome in the same line.
- **`view` shows one action with everything around it.** That includes its outcome, the text of the rule, and the grant. It also has who asked for the launch, up to a person.
- **An action without an outcome is `open`** while its writer runs, and `unknown` once the writer has ended without one.
- **An action belongs to a time if any part of it does.** If a connection opens before midnight and closes after it, the answers for both days have it.
- **`--sum` adds up connections and bytes for each destination.** The bytes of an open connection aren't known before it closes. The sum has a line with the number of those. It also lists UDP and the names that the workload looked up, because a lookup sends something too.
- **A name can belong to more than one object over time,** such as a secret that somebody deleted and created again. The command then lists them with their IDs and dates, and asks for one.
- **Each grant shows who could use a secret, and who did.** Beside the holder are the number of its requests and the time of the last one, from the [gateways' tables](events.md#what-gets-in-and-what-doesnt). Those keep a request for 30 days. For older grants, the line says so.
- **`view` can't show everything that a rule looked at.** The log keeps the rule's text, and the fields of the request. It doesn't keep the groups and roles of that moment, and says so.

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
  Known      for the whole time
```

### Text from a workload

A guest chooses the names in its lookups, and the paths of its programs. Such text can contain control characters, or instructions for an agent.

- **In a terminal,** the commands show everything outside printable text as a code, such as `\u001b`. That includes characters that change the direction of the text.
- **Claims have a label,** such as `gh (says the workload)`.
- **In JSON and in an export,** the text is a JSON string and otherwise unchanged. Whatever shows it later has to do the same as the commands.

## API

| Request | For |
| --- | --- |
| `GET /api/v1/audit-records` | `list`. Filters: `event`, `actor`, `launch_id`, `workload_id`, `object`, `grant_id`, `refused`, `since`, and `until`. The newest come first, in pages |
| `GET /api/v1/audit-records/{id}` | `view` |
| `POST /api/v1/audit-exports` | `export`. The answer is a stream |
| `POST /api/v1/audit-verifications` | `verify`, on the server |

A request can only read. Records come from actions.

## Who may read

**Only the operator reads the log.** To an attacker, it shows what an operator could notice, and which sites others can use. Other people and agents get a permission for it [once somebody needs that](index.md#left-for-later).

Callers can't sign in yet. Until they can, the operator is whoever uses the server's socket as its own user, and that includes an agent that a person runs outside a workload.

**`list`, `view`, and `export` make one `audit.read` record for each call,** with the filter. It leaves out the number of results, because no question needs that. `verify` only gives counts and doesn't have a record.

- **A further page of the same query doesn't make another record.** The server signs a cursor with the filter, the caller, and the ID of the first `audit.read`. It's valid for 15 minutes, and only for the same caller and filter. For each page, the server still checks whether the caller may read.
- **Reading never waits for its record.** If the server can't write it, the answer says so, and a [gap](writing.md#gaps) follows. That's the same for `export`, because an operator may need a copy before repairing the database.

## Export

`afakt audit export --since DATE --until DATE FILE` writes an archive:

| File | Contents |
| --- | --- |
| `records.jsonl` | The records, one in each line, with the stored bytes |
| `chains.json` | The coverage, the version of afakt, and for each chain its writer, public key, and last checkpoint. Also the first number in the file, and the hash before it |
| `checkpoints.jsonl` | The checkpoints with the observer's signatures |
| `policies/` | Each version of the rules that a record refers to |

**An export takes a time, and no other filter.** For each chain, it has every number between the first and the last one, so it can show that nothing between them is missing. A filtered one couldn't. For a part of the records, use `list --json`.

**`afakt audit verify FILE` checks an export without a server,** on any computer. The observer prints its public key when somebody sets it up. Keep that key, and pass it with `--observer-key`. `verify` ignores a key from the file itself, because that wouldn't prove anything. For the records of a workload, the export has to go back to the workload's start, where the server's chain has the key of its supervisor.

## Results of verify

```text
$ afakt audit verify
Server     791,204 records fit. The observer confirmed 791,202 of them, 40 s ago
Workloads  8,912 chains fit, with 1,408,096 records
Pending    workload api-fix, since 02:14:03 UTC
Unknown    nothing
Expired    before 2026-09-26 for workloads, before 2025-12-25 for the server
Result     verified
```

| Result | Meaning | Exit code |
| --- | --- | --- |
| `verified` | Everything fits, and a checkpoint of the observer covers the server's chain up to the time in the output. What came after it only fits by itself | 0 |
| `chain-only` | Everything fits, and there's no checkpoint from outside | 0, with a warning |
| `gaps` | What's there fits, but the log says that records are missing | 1 |
| `changed` | Something doesn't fit. The output has the first record that's wrong | 1 |

**A script that needs the observer's word passes `--max-unconfirmed 10m`.** The exit code is then 1 if there's no checkpoint, or if the last one is older. Every running workload is pending for some seconds, and that doesn't change the result.
