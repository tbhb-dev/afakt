---
type: Architecture
title: Storage of the audit log
description: The tables of the audit log in SQLite and PostgreSQL, and how long records stay. Also how afakt deletes them, the space they need, and what a backup contains.
x-afakt-id: 01mangbt68eg2rz8w4x0r4k343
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
sidebar: {label: Storage, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Storage of the audit log

Records are in the server's own database, for the same time in both of its modes. This page is for people and agents who build the store, and for operators who plan disk space. The whole page is a proposal.

## One database

**The records are in the same database as the state.** Only that way can a change and its record be [one transaction](writing.md#three-orders). A second SQLite file would be smaller to back up. But in SQLite's mode with a write-ahead log, a transaction over two files [isn't safe in a crash](https://www.sqlite.org/lang_attach.html): one file can have its part, and the other one not.

**A commit has to be on the disk when it returns.** For that, the databases need these settings:

| Database | Setting | Reason |
| --- | --- | --- |
| SQLite | `journal_mode=wal` and `synchronous=full` | With the default journal, `full` [isn't always enough](https://www.sqlite.org/pragma.html#pragma_synchronous) after a power failure. That's how `main` opens it today |
| SQLite on a Mac | `fullfsync=on` as well | [It's off by default](https://www.sqlite.org/pragma.html#pragma_fullfsync), and only Macs have it |
| PostgreSQL | `synchronous_commit=on`, its default | The server refuses to start with `off` |

## Tables

| Table | One row for | Columns |
| --- | --- | --- |
| `audit_records` | Each record | `id`, `chain_id`, `sequence`, `hash`, `body` (the exact bytes), `created_at` (when the server stored it), and copies of the fields that people search for: time, event, stage, intent, actor, workload, launch, object, decision, grant, and trace |
| `audit_chains` | Each chain | Its writer, its start and end, the latest number and hash, and up to which number records have expired |
| `audit_checkpoints` | Each checkpoint | The number, the hash, and the observer's signature |

- **`body` is bytes, and not JSON for the database.** PostgreSQL's `jsonb` changes the order and the spaces, and the hash wouldn't fit anymore.
- **The copies only help to find a record.** `verify` compares them with `body`.
- **No table has a foreign key to a record,** and a record has none either. It stays after somebody deletes its object.
- **Indexes:** time, launch, object, actor, and intent.
- **Triggers refuse each change,** as they do today in `secret_audit_events`. They let a row go only if its chain says that it has expired. In PostgreSQL, the server's role also has no right to change a record. Both stop mistakes, and not somebody with the database's own rights. [Integrity](integrity.md#against-whom-this-helps) covers that.

These tables replace `secret_audit_events`. The migration deletes the old one with its entries. At its start, the server uses that table to [find an interrupted `create`](../secrets/rotation.md#after-a-crash). It then looks for the intent of `secrets.create` instead. This is the only place where afakt itself depends on the log.

## How long records stay

| Records | Kept | Reason |
| --- | --- | --- |
| Chains of supervisors: names, connections, and violations | 90 days after the chain's end (proposed) | People ask what a workload sent when they hear about a problem, and most hear of it within weeks. Four of five records are of this kind |
| The server's chain: everything else | 365 days (proposed) | Who had a credential, and who changed a rule, still matters after months. The amount is small |
| Checkpoints | As long as the records that they cover | |
| Versions of the rules | As long as a record refers to them | |

**Each chain has one period, and never a mix.** Records then go from the start of a chain, and no hole appears in the middle. That's also why the server writes [its own records](events.md#life-of-a-workload) about a quarantine. They stay for the year, after the supervisor's chain has gone.

**A setting changes each period.** The shortest is 7 days. A change is an event itself, `audit.set-retention`.

**To keep records longer, export them.** A lock against deletion, as companies need for a lawsuit, has no use here yet.

### Expiry

Once a day, the server deletes what's too old, in one transaction for each part of a chain:

1. It writes `audit.expire` with the chain, the last number that goes, and its hash.
2. It writes that number into `audit_chains`.
3. It deletes the rows, at most 5,000 at a time.

The next record in the chain still has the hash of the last one that went, so `verify` works on the rest as before. `verify` says that the chain starts at that number because of expiry. If rows are missing without an `audit.expire`, that's an error.

**PostgreSQL could drop a whole month at once,** with one [partition](https://www.postgresql.org/docs/18/ddl-partitioning.html) for each. That's faster. It lost, because SQLite can't do it, and a partitioned table can't check that an ID is unique over all months. With 20,000 records a day, nobody notices the difference.

### Removing the text of one record

A password can still get into the arguments of a command. `afakt audit redact RECORD --reason TEXT` removes the `body` and the copies, and keeps the number and the hash. The chain still fits. `verify` lists the record as redacted, and `audit.redact` says who did it and why.

Only a person can do that, and only for one record at a time. Backups and exports still have the text, and the command says so. For the password itself, change it.

## Growth

[A normal day](events.md#a-normal-day) has 19,371 records, of which 15,500 are in the chains of supervisors.

A test wrote 300,000 made-up records into SQLite. They had the fields and the indexes of this design. Before indexing, the averages were 941 bytes for a connection's intent, 523 for its outcome, and 755 for a name lookup. With the copies and the indexes, a record took **1.7 KB** in the database.

| | Calculation | Size |
| --- | --- | --- |
| One day | 19,371 × 1.7 KB | 33 MB |
| Connections, after 90 days | 15,500 × 90 × 1.7 KB | 2.4 GB |
| Everything else, after a year | 3,871 × 365 × 1.7 KB | 2.4 GB |
| **The whole log after a year, and from then on** | | **4.8 GB** |
| For comparison: a year without expiry | 19,371 × 365 × 1.7 KB | 12 GB |

- **Twice the launches means nearly twice the size.** A day with 1,000 launches would end at about 35 GB.
- **SQLite's file doesn't shrink after an expiry.** It uses the free pages again, so it stays at its largest size.
- **PostgreSQL should need less,** because it stores an ID in 16 bytes and not as text. Nobody has measured it.
- **If that's too much, a shorter period for connections helps first.** Each 10 days less save 0.26 GB.

The server warns when the log is larger than a limit, by default 10 GB. It never deletes earlier because of that. Otherwise, a workload could push out old records by making new ones.

## Backup and restore

- **A backup of the database has the log in it.** It has no secrets, but shows who did what. Protect it like the database.
- **A record that has expired is still in older backups.** Keep them for a shorter time than the records, or accept that.
- **After a restore, the log has a gap,** and says so. [Integrity](integrity.md#after-a-restore) has the steps.
- **A new database starts a new log.** Export the old one first.

## Open questions

- **How long does afakt keep records?** Recommendation: 90 days for connections and 365 days for everything else. One year for all would need 12 GB instead of 4.8 GB. With 30 days for connections, it would be 3.2 GB.
