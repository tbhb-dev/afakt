---
type: Architecture
title: Reading the audit log
description: The commands that answer the questions of an audit, and how each answer says what it covers. Also who may read the log, and how to export and check it.
x-afakt-id: 01mangbt6xegyawr37dv5nsb9t
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:53:12Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T04:53:12Z"
tags: [afakt, audit, architecture]
sidebar: {label: Reading the log, order: 7}
x-afakt-relations:
  describes:
    - ../../../../../../systems/audit-commands.yaml
    - ../../../../../../requirements/command-line-tool/audit-commands/coverage-of-answers.yaml
    - ../../../../../../requirements/command-line-tool/audit-commands/find-changed-record.yaml
    - ../../../../../../requirements/command-line-tool/audit-commands/find-changed-rules.yaml
    - ../../../../../../requirements/command-line-tool/audit-commands/check-an-export.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Reading the audit log

This page has the ways to get answers out of the log. It's for operators, and for people and agents who build the commands. The page is a proposal, because the log has no reader yet.

## Coverage

**An empty answer can mean that nobody did anything, or that the server doesn't know yet.** These two must never look the same. A supervisor writes to its own computer first, so the server can be missing the latest records of a workload. For that reason, each answer starts with its **coverage**. It says which writers have reported, and up to when.

For each writer, a time is in one of four states:

| State | Meaning | Comes from |
| --- | --- | --- |
| `known` | The server has every record from this time. An empty result means that nothing happened | The writer's latest [checkpoint](integrity.md#checkpoints), or the end of its chain. For the server, it's the moment when it read its database |
| `pending` | The writer may have records that aren't in the database yet | The time after the latest checkpoint of a chain that hasn't ended. Also what the server itself [couldn't save yet](writing.md#effect-first) |
| `unknown` | Records are missing, and may never come | An [`audit.gap`](writing.md#gaps), or a time before the log existed |
| `expired` | The records were there, and are too old now | The newest [`audit.expire`](storage.md#expiry) |

- **Every writer counts that could have a record in the answer.** With `--workload`, that's the workload's supervisor and the server. Without a filter, it's every chain from that time.
- **A supervisor that has never reported counts too,** because the server knows its chain from the certificate.
- **A quiet supervisor still sends a checkpoint every minute.** With that, the server knows that there was nothing. For a running workload, the last minute can always be `pending`.

An operator asks about a workload whose computer lost its network at 02:14:

```text
$ afakt audit list --workload api-fix --action network.connect --since 02:00
Known until 02:14:03 UTC. 1 of 2 writers hasn't reported since then:
  workload api-fix  pending

No matching records until 02:14:03.
```

Later, the network is back:

```text
$ afakt audit list --workload api-fix --action network.connect --since 02:00 --until 02:30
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

## The questions as commands

| Question | Command |
| --- | --- |
| Which launch pushed this commit, who asked for it, and with which credential? | `afakt audit list --object commit:COMMIT`, then `afakt audit view RECORD` |
| Which workload made a claim that can't be true? | `afakt audit list --claims contradicts` |
| What did this launch do? | `afakt audit list --launch LAUNCH` |
| Which launches could use this secret since May, and which did? | `afakt audit list --object secret:codex-primary --action secrets.grant --since 2026-05-01` |
| Why was this refused? | `afakt audit list --launch LAUNCH --refused`, then `afakt audit view RECORD` |
| Which workloads connected to this site? | `afakt audit list --object endpoint:files.example.com:443` |
| What left this workload last night? | `afakt audit list --workload WORKLOAD --action 'network.*' --since 2026-12-24T20:00 --until 2026-12-25T08:00 --sum` |
| Who changed the rules last week? | `afakt audit list --action policies.update --since 7d` |
| Which version of afakt ran then? | `afakt audit list --action afakt.start --until 2026-12-01` |
| Is anything missing or changed? | `afakt audit verify` |

- **`list` shows one line for each action,** with its outcome in the same line.
- **`view` shows one action with everything around it.** That includes its outcome, the text of the rule, and the grant. It also has who asked for the launch, up to a person.
- **An action without an outcome is `open`** while its writer runs. It's `unknown` once the writer has ended, or if a [gap](writing.md#gaps) covers the time.
- **An action belongs to a time if any part of it does.** If a connection opens before midnight and closes after it, the answers for both days have it, each with all its bytes.
- **A name counts from its first lookup until the launch ends,** or without one, until the next launch or the workload's stop. The answer for one night then has every name that the workload [may have asked for](actions.md#network), with the time of the first lookup.
- **A push of more than 50 commits only names the [latest 50](actions.md#github).** If a search for a commit finds nothing, the answer lists each such push of that time, so that nobody takes it for a no.
- **`--sum` adds up connections and bytes for each destination.** It also lists UDP and the names. The bytes of an open connection aren't known before it closes, so a line has the number of those.
- **A name can belong to more than one object over time,** such as a secret that somebody deleted and created again. The command then lists them with their IDs and dates, and asks for one.
- **A grant says who could use a secret.** What's known about its use stands beside it: the number of requests in the [gateways' tables](actions.md#what-gets-in-and-what-doesnt), or `none`. For an older grant, the time before their 30 days is `expired`. For a push or a fetch, the record itself has the grant.

An example:

```text
$ afakt audit view audit_record_01kd2y8m3zf5s9q7v4x6n0t1ab
network.connect  allowed  api.github.com:443
  When       2026-12-25 02:14:07 UTC, for 44.7 s
  Outcome    succeeded, closed-by-guest, 48.2 kB sent, 90.3 kB received
  Rule       row-github (version 42): permit tcp *.github.com 443
  Program    /usr/bin/gh (says the workload; its image has a file with this path and hash)
  Launch     agent_launch_01kd2y7b0hn3v8q5t2c6z4k9sf
  Asked by   person ada, with afakt agent start, 2026-12-25 02:11:30 UTC
  Known      for the whole time
```

### Text from a workload

A guest chooses the names in its lookups, and the paths of its programs. Such text can contain control characters, or instructions for an agent.

- **In a terminal,** the commands show everything outside printable text as a code, such as `\u001b`. That includes characters that change the direction of the text.
- **Claims have a label,** such as `gh (says the workload)`. If somebody [checked](claims.md) one, the label says that too.
- **In JSON and in an export,** the text is a JSON string and otherwise unchanged. Whatever shows it later has to do the same as the commands.

## Who may read

**Only the operator reads the log.** To an attacker, it shows what an operator could notice, and which sites others can use. Other people and agents get a permission for it [once somebody needs that](index.md#left-for-later). An agent that works on an [alarm](writing.md#alarms) can only have the server save an export. The server puts it into a folder that the agent can't open.

Callers can't sign in yet. Until they can, the operator is whoever uses the server's socket as its own user, and that includes an agent that a person runs outside a workload. The commands use that socket too. An API for other programs [comes later](index.md#left-for-later).

**`list`, `view`, and `export` make one `audit.read` record for each call,** with the filter. `verify` only gives counts and doesn't have a record.

- **`list` shows the newest 1,000 actions,** and says if there are more. `--until` gets the ones before. A sum always covers all.
- **Reading never waits for its record.** If the server can't write it, the answer says so, and a gap follows.

## Export

`afakt audit export FILE` writes the whole log of that moment into an archive:

| File | Contents |
| --- | --- |
| `records.jsonl` | The records, one in each line, each with its [fingerprint](record.md#the-bytes-of-a-record). Any tool that reads the Open Cybersecurity Schema Framework (OCSF) can read this file |
| `chains.json` | The coverage, the version of afakt, and for each chain its writer and last checkpoint |
| `checkpoints.jsonl` | The checkpoints with the observer's signatures |
| `policies/` | Each version of the rules that a record refers to. `verify` compares each text with its [SHA-256 in the log](record.md#the-decision), also after the record of the change [has expired](storage.md#expiry) |

**An export has no filter, not even a time.** The proof for a workload's records starts with its key in the server's chain, and ends with a checkpoint after them. A part of the log could lack either. After a year, an export has [about 0.2 GB](storage.md#growth), and 3 GB once somebody unpacks it. For only some records, without a proof, use `list --json`.

**`afakt audit verify FILE` checks an export without a server,** on any computer.

- **The observer's public key is optional,** as `--observer-key`. Without it, such as with [one computer only](integrity.md#with-one-computer-only), an undamaged file is `unconfirmed`, and a damaged one still `changed`. The observer prints the key at its setup, so keep it. A key from the file wouldn't prove anything.
- **The output has the number and time of the latest checkpoint in the file.** With the key, that confirms the log up to there, and what came later only fits by itself. If that time is much older than the export, somebody may have cut off the end.
- **It treats the file as hostile.** It reads one line at a time and never writes any of it to the disk. Each line has a size limit, and so has the whole unpacked file.

## Results of verify

```text
$ afakt audit verify
Server     791,204 records fit. The observer confirmed them up to 791,202, 40 s ago
Workloads  8,912 chains fit, with 1,408,096 records
Pending    workload api-fix, since 02:14:03 UTC
Unknown    nothing
Expired    before 2026-09-26 for workloads, before 2025-12-25 for the server
Result     verified
```

| Result | Meaning | Exit code |
| --- | --- | --- |
| `verified` | Everything fits, and the observer has confirmed the server's chain, except for records from the last 10 minutes | 0 |
| `unconfirmed` | Everything fits, but older records wait for the observer too, or there's no observer or key | 0, with a warning |
| `gaps` | What's there fits, but the log says that records are missing | 1 |
| `changed` | Something doesn't fit. The output has the first record that's wrong | 1 |

A quiet server is still `verified`, because it has no records that wait. Every running workload is pending for some seconds, and that doesn't change the result. A script finds the result and the last checkpoint with `--json`.
