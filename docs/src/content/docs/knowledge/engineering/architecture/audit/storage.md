---
type: Architecture
title: Storage of the audit log
description: The tables of the audit log in SQLite and PostgreSQL, and how long records stay. Also how afakt deletes them, the space they need, and what a backup contains.
x-afakt-id: 01mangbt68eg2rz8w4x0r4k343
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
sidebar: {label: Storage, order: 6}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/audit-retention.yaml
    - ../../../../../../constraints/postgresql-jsonb-bytes.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Storage of the audit log

Records are in the server's own database, for the same time in both of its modes. This page is for people and agents who build the store, and for operators who plan disk space. The whole page is a proposal.

## One database

**The records are in the same database as the state.** Only that way can a change and its record be [one transaction](writing.md#one-rule-for-each-branch). A second SQLite file would make each commit slower, and a backup would need both files from the same moment.

**A commit has to be on the disk when it returns.** The databases need these settings for that:

| Database | Setting | Reason |
| --- | --- | --- |
| SQLite | `synchronous=extra`, and `fullfsync=on` for a Mac | `main` has both. With less, a power failure can [undo the last commit](https://www.sqlite.org/pragma.html#pragma_synchronous) |
| PostgreSQL | `fsync=on` and `synchronous_commit=on` | These are its defaults. With either of them off, a crash [can lose commits](https://www.postgresql.org/docs/18/runtime-config-wal.html). The server refuses to start then (proposed) |

With these settings, a commit with one record took 1.5 ms in a test on Linux (the median of 300). On a busy Mac, commits [took 21 ms](https://github.com/tbhb-dev/afakt/pull/1532) on average. SQLite's write-ahead log is faster, with 0.5 and 7 ms. `main` doesn't use it: after a crash, a copy of the database's one file would then lack the latest data.

## Tables

| Table | One row for | Columns |
| --- | --- | --- |
| `audit_records` | Each record | The chain and the number, `body` (the [exact bytes](record.md#the-bytes-of-a-record)), the fingerprint, when the server stored it, and copies of what people search for: ID, time, action, intent, actor, workload, launch, grant, and whether afakt refused it |
| `audit_objects` | Each object of a record | The object's type and ID, and the record. A push with five commits has six rows |
| `audit_chains` | Each chain | Its writer, the public key, the latest checkpoint with its signature, whether the chain has ended, and the [first number that's still there](#expiry) with the hashes before it |
| `audit_checkpoints` | Each checkpoint of the observer | The number, the [running hash](integrity.md#the-running-hash), the time, and the signature |

- **`body` is bytes, and not JSON for the database.** PostgreSQL's `jsonb` changes the order and the spaces, and the hash wouldn't fit anymore.
- **The copies only help to find a record.** `verify` compares them with `body`.
- **No table has a foreign key to a record,** and a record has none either. It stays after somebody deletes its object.
- **Triggers refuse each change to a record,** as they do today in `secret_audit_events`. They let a row go only if its chain says that it has expired. In PostgreSQL, the server's role also has no right to change a record. Both stop mistakes, and not somebody with the database's own rights. [Integrity](integrity.md#against-whom-this-helps) covers that.

These tables replace `secret_audit_events`. After a crash, the server [finds an interrupted `create`](../secrets/rotation.md#after-a-crash) there. It then looks for the intent of `secrets.create` instead. This is the only place where afakt itself depends on the log.

## How long records stay

| Records | Kept (proposed) | Reason |
| --- | --- | --- |
| Chains of supervisors: names, connections, and violations | 90 days after the workload's end | People ask what a workload sent when they hear about a problem. Nine of ten records are of this kind |
| The server's chain: everything else | 365 days, and longer if a supervisor's chain still needs it | Who had a credential, and who changed a rule, still matters after months. The amount is small |
| Checkpoints of the observer | As long as the records that they cover | |
| Versions of the rules, and their hashes | As long as a record refers to them | `verify` can then still show that nobody has changed the text |

**Choose the time by how late you'd still look.** After it, the log can only say that it doesn't know anymore.

A setting changes each period, and the shortest is 7 days. To keep records longer, [export](reading.md#export) them.

### Expiry

Once a day, the server deletes what's too old:

- **A supervisor's chain goes as a whole,** 90 days after its end. A supervisor that the server has [given up on](writing.md#a-worker-without-a-connection) counts as ended.
- **The server's chain loses its oldest records,** but never those that a remaining supervisor's chain needs. That's the one with its key, and the one that says who asked for its launch.

The steps:

1. The server writes `audit.expire`. That has the two dates, the supervisors' chains that go, the first number that stays in its own chain, and the fingerprint and the running hash before it. It also has the version and the SHA-256 of the rules in force, and of each older version that a remaining record refers to. Long lists need more than one record. In the same transaction, it marks what goes in `audit_chains`. Answers leave these records out from then on.
2. It deletes the rows, at most 5,000 at a time. After a crash, the next run deletes the rest.

- **`verify` starts at the hashes that are in `audit.expire`.** Wrong ones there would show at the observer's next checkpoint. If rows or chains are missing beyond what it names, it's an error.
- **The newest `audit.expire` always stays,** with all its parts. Each answer uses it to call the time before that `expired`.
- **The hash of a version of the rules outlasts its own record.** Rules can be in force for years, but their `policies.update` goes after one. From then on, the hash is in each `audit.expire`. `verify` compares all copies that are still there. If one is wrong, it differs from the older ones.
- **An outcome can outlast its intent.** `view` then says that the intent has expired.
- **Expired rows can still be in free pages of the file,** and in backups and exports. Keep backups for a shorter time than the records, or accept that.

## Growth

[A normal day](actions.md#a-normal-day) has 17,973 records, of which 15,800 are in the chains of supervisors.

A [test](https://github.com/tbhb-dev/afakt/issues/1509#issuecomment-8154421975) wrote 20 such days into SQLite 3.54, with made-up values, the tables of this page, and indexes on the ID, time, intent, launch, workload, and grant. On average, `body` had 1,628 bytes for a connection's intent, 918 for its outcome, 1,074 for a name lookup, and 1,308 for a grant. With the copies and the indexes, a record took **2.1 KB** in the database.

| | Calculation | Size |
| --- | --- | --- |
| One day | 17,973 × 2.1 KB | 38 MB |
| Chains of supervisors, after 90 days | 15,800 × 90 × 2.1 KB | 3.0 GB |
| The server's chain, after a year | 2,173 × 365 × 2.1 KB | 1.7 GB |
| **The whole log after a year, and from then on** | | **4.7 GB** |

| Another choice | Size |
| --- | --- |
| 30 days for supervisors | 2.7 GB |
| A year for everything | 13.8 GB |
| 1,000 launches a day instead of 100 | 41 GB |

- **The Open Cybersecurity Schema Framework (OCSF) makes the log about twice as large** as afakt's own format would. Its names are longer, and each record says again which version, product, and profiles it has.
- **SQLite's file doesn't shrink after an expiry.** It uses the free pages again, so it stays at its largest size.
- **Each full backup is another copy** of the same size. An export has only the records. That's 3 GB as text, or 0.2 GB in a compressed archive.
- **These come on top:** up to 64 MiB for each running workload on its worker, and the [gateways' tables](actions.md#what-gets-in-and-what-doesnt). The observer's checkpoints need less than 1 MB.
- **Nobody has measured PostgreSQL,** or a real day.

The server warns when the log is larger than a limit, by default 10 GB. It never deletes earlier because of that. Otherwise, a workload could push out old records by making new ones.

## Backup and restore

- **A backup of the database has the log in it,** so protect both alike.
- **After a restore, the log has a gap,** and says so. [Integrity](integrity.md#after-a-restore) has the steps.
- **A new database starts a new log.** Export the old one first.
