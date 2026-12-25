---
type: Architecture
title: Storage of the audit log
description: The tables of the audit log in SQLite and PostgreSQL, and how long records stay. Also how afakt deletes them, the space they need, and what a backup contains.
x-afakt-id: 01mangbt68eg2rz8w4x0r4k343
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
sidebar: {label: Storage, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Storage of the audit log

Records are in the server's own database, for the same time in both of its modes. This page is for people and agents who build the store, and for operators who plan disk space. The whole page is a proposal.

## One database

**The records are in the same database as the state.** Only that way can a change and its record be [one transaction](writing.md#one-rule-for-each-branch). A second SQLite file would be smaller to back up. But in SQLite's mode with a write-ahead log, a transaction over two files [isn't safe in a crash](https://www.sqlite.org/lang_attach.html): one file can have its part, and the other one not.

**A commit has to be on the disk when it returns.** The databases need these settings for that, and the server checks them at its start:

| Database | Setting | Reason |
| --- | --- | --- |
| SQLite | `journal_mode=wal` and `synchronous=full` | `main` uses the default journal with `full`. On some file systems, that can [lose the last commit](https://www.sqlite.org/pragma.html#pragma_synchronous) after a power failure |
| SQLite on a Mac | `fullfsync=on` as well | [It's off by default](https://www.sqlite.org/pragma.html#pragma_fullfsync), and only Macs have it |
| PostgreSQL | `fsync=on` and `synchronous_commit=on` | These are its defaults. With either of them off, a crash [can lose commits](https://www.postgresql.org/docs/18/runtime-config-wal.html). The server refuses to start then |

SQLite could also keep the default journal, with `synchronous=extra`. That's as safe, and lost because it's slower. A commit with one record took 1.8 ms that way in a test on Linux, and 0.5 ms with the write-ahead log (the median of 300 each). Nobody has cut the power to test either of them.

## Tables

| Table | One row for | Columns |
| --- | --- | --- |
| `audit_records` | Each record | The chain and the number, `body` (the exact bytes), when the server stored it, and copies of what people search for: ID, time, event, intent, actor, workload, launch, grant, and whether afakt refused it |
| `audit_objects` | Each object of a record | The object's type and ID, and the record. A push with five commits has six rows |
| `audit_chains` | Each chain | Its writer, the public key, the latest checkpoint with its signature, whether the chain has ended, and the [first number that's still there](#expiry) with the hash before it |
| `audit_checkpoints` | Each checkpoint of the observer | The number, the hash, the time, and the signature |

- **`body` is bytes, and not JSON for the database.** PostgreSQL's `jsonb` changes the order and the spaces, and the hash wouldn't fit anymore.
- **The copies only help to find a record.** `verify` compares them with `body`.
- **No table has a foreign key to a record,** and a record has none either. It stays after somebody deletes its object.
- **Triggers refuse each change to a record,** as they do today in `secret_audit_events`. They let a row go only if its chain says that it has expired. In PostgreSQL, the server's role also has no right to change a record. Both stop mistakes, and not somebody with the database's own rights. [Integrity](integrity.md#against-whom-this-helps) covers that.

These tables replace `secret_audit_events`. At its start, the server uses that table to [find an interrupted `create`](../secrets/rotation.md#after-a-crash). It then looks for the intent of `secrets.create` instead. This is the only place where afakt itself depends on the log.

## How long records stay

| Records | Kept (proposed) | Reason |
| --- | --- | --- |
| Chains of supervisors: names, connections, and violations | 90 days | People ask what a workload sent when they hear about a problem. Nine of ten records are of this kind |
| The server's chain: everything else | 365 days | Who had a credential, and who changed a rule, still matters after months. The amount is small |
| Checkpoints of the observer | As long as the records that they cover | |
| Versions of the rules | As long as a record refers to them | |

**Choose the time by how late you'd still look.** After it, the log can only say that it doesn't know anymore.

**Each chain has one period, and never a mix.** Records then go from the start of a chain, and no hole appears in the middle. For the same reason, the server also records a quarantine [that a supervisor started](events.md#life-of-a-workload), and keeps that record for the year.

A setting changes each period, and the shortest is 7 days. To keep records longer, [export](reading.md#export) them.

### Expiry

Once a day, the server deletes what's too old:

1. It writes `audit.expire`. That has the two dates before which records go. For each chain that loses only its start, it also has the first number that stays, and the hash before it.
2. In the same transaction, it writes these numbers into `audit_chains`.
3. It deletes the rows, at most 5,000 at a time.

- **The time of the record counts, and not the end of its chain.** A workload that runs for months loses its oldest records like any other.
- **`verify` starts at the hash that's in `audit.expire`,** so the rest of the chain still fits. If rows are missing beyond that, it's an error.
- **The newest `audit.expire` always stays,** even if nothing else has happened for a year. It says where the log begins, and each answer uses it to call the time before that `expired`.
- **Expired rows can still be in free pages of the file,** and in backups and exports. Keep backups for a shorter time than the records, or accept that.

**PostgreSQL could drop a whole month at once,** with one [partition](https://www.postgresql.org/docs/18/ddl-partitioning.html) for each. That's faster. It lost, because SQLite can't do it, and 18,000 records a day don't need it.

## Growth

[A normal day](events.md#a-normal-day) has 17,973 records, of which 15,800 are in the chains of supervisors.

A test wrote 20 such days into SQLite 3.46, with made-up values, the tables of this page, and indexes on the ID, time, intent, launch, workload, and grant. On average, it took 640 bytes for a connection's intent, 380 for its outcome, 614 for a name lookup, and 582 for a grant. With the copies and the indexes, a record took **1.08 KB** in the database.

| | Calculation | Size |
| --- | --- | --- |
| One day | 17,973 × 1.08 KB | 19 MB |
| Chains of supervisors, after 90 days | 15,800 × 90 × 1.08 KB | 1.5 GB |
| The server's chain, after a year | 2,173 × 365 × 1.08 KB | 0.9 GB |
| **The whole log after a year, and from then on** | | **2.4 GB** |

| Another choice | Size |
| --- | --- |
| 30 days for supervisors | 1.4 GB |
| A year for everything | 7.1 GB |
| 1,000 launches a day instead of 100 | 21 GB |

- **SQLite's file doesn't shrink after an expiry.** It uses the free pages again, so it stays at its largest size. The write-ahead log beside it needs some megabytes more.
- **Each full backup is another copy** of the same size.
- **Nobody has measured PostgreSQL,** or a real day.

The server warns when the log is larger than a limit, by default 10 GB. It never deletes earlier because of that. Otherwise, a workload could push out old records by making new ones.

## Backup and restore

- **A backup of the database has the log in it.** It has no secrets, but shows who did what. Whoever can read the backup can read the log, so protect both alike.
- **After a restore, the log has a gap,** and says so. [Integrity](integrity.md#after-a-restore) has the steps.
- **A new database starts a new log.** Export the old one first.

## Open questions

- **How long does afakt keep records?** Recommendation: 90 days for the chains of supervisors and 365 days for the server's. If you'd look into a connection only within a month, 30 days save 1 GB.
