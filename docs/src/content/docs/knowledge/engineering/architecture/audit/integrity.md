---
type: Architecture
title: Integrity of the audit log
description: How afakt links audit records, how somebody notices a record that's missing or changed, and what a checkpoint proves. Also what it can't show.
x-afakt-id: 01manga4zjf6d9apprpbxkhzaz
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:30:10Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T04:30:10Z"
tags: [afakt, audit, architecture]
sidebar: {label: Integrity, order: 5}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/audit-chain.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Integrity of the audit log

An audit log with holes that nobody notices answers no question. This page says how a missing or changed record shows, and which changes nobody would notice. It's for people who review the design, and for people and agents who build it. The whole page is a proposal.

**The log guards against faults, and against guests.** A bug, a damaged disk, or a restored backup has to show, and so does a record that a guest keeps from the server. It doesn't guard against the server's own user, because the threat model counts the user's computers and every account on them as [trusted](../../security/assumptions/trusted-computers.md).

## The chain

**Each writer has a chain of its own.** The server has one for as long as its database exists, and each start of a supervisor begins a new one. In a deployment with more than one server, each server has its own.

- **The writer numbers its records from 1, without a hole,** in `metadata.sequence`. In the server, the transaction that writes the record also gives out the number, as its last step.
- **Each record has the fingerprint of the one before it.** For such links, the Open Cybersecurity Schema Framework (OCSF) has [`attestation_list`](https://schema.ocsf.io/1.10.0/objects/attestation). Its entry has the chain's ID in `chain_uid`, and in `prev_event` the ID and the fingerprint of the record before. The first record of a chain has no `prev_event`.
- **A fingerprint covers the whole record,** in its [fixed form](record.md#the-bytes-of-a-record), and with it the fingerprint before. A change to one record breaks the link of the next one. It's a hash by the Secure Hash Algorithm 256 (SHA-256).
- **A supervisor's chain ends with `audit.close`.** The server writes one at each clean end, and its chain goes on at the next start.

**The server knows a supervisor's chain before its first record.** Each supervisor makes a key for its chain at the start, and keeps it only in memory. The public half goes to the server with the first request for a certificate. The server writes it into its own log, in `certificates.issue`. From then on, a chain that's missing or has another key shows.

## Checkpoints

**A checkpoint says which number and fingerprint a supervisor's chain had at a time.** The supervisor signs one with each write to its file, and the server keeps the latest. Whoever carries the records can't change or drop one unnoticed. That matters for the [proxy](writing.md#who-writes), which a guest could control.

![The server's chain has records 1 to 3. Record 1 has the public key for the checkpoints that a supervisor signs for its own chain. The supervisor has signed the number and fingerprint of its record 1.](./checkpoint.d2)

**The server's own chain has no checkpoints.** It writes to its own database, so nobody carries these records. [What lost](#what-lost) has the reason in full.

## Signs of a change

| What happened | How it shows |
| --- | --- |
| Records in the database are missing, changed, or swapped | The next record's `prev_event` doesn't fit |
| The end of the server's chain is missing | After a restore, there's an [`audit.gap`](#after-a-restore). Otherwise, nothing shows |
| The end of a supervisor's chain is missing | There's no `audit.close`. Each answer then calls its end `pending` or `unknown`. If the server's latest checkpoint covers a missing record, `verify` names it |
| A supervisor's whole chain is missing | `certificates.issue` in the server's chain names it, and no [`audit.expire`](storage.md#expiry) does |
| No one ever wrote the record | It doesn't. The [tests](adding-an-action.md#tests) have to prevent that |

**The server checks its own log at its start, and then once a day.** That finds a bug, a damaged disk, or a restore. In a [test](storage.md#growth), a Python script read and checked 360,000 records in 3 seconds. The [whole log](storage.md#growth) has 2.2 million. `afakt audit verify` does the same check, also for an [export](reading.md#export).

## Against whom this helps

| Who | What they can do | What helps |
| --- | --- | --- |
| A hostile guest, root included | Lie in its [claims](claims.md). Cause thousands of records | It can't write or delete any. Claims have a label, and [limits](writing.md#limits) apply |
| A proxy under the guest's control | Hold records and receipts back | It can't change them. The workload is `pending`, and after 5 minutes without a receipt, its [external connections close](../workloads/network-policies.md#age-limit-of-the-rules) |
| A guest that [took over its supervisor](../../security/threats/host-process-takeover.md) | Lie in new records, or stop them | The server has everything up to the last receipt, and the supervisor can't change that. A chain without its end shows |
| A guest that [took over the server](../../security/threats/host-process-takeover.md) | Everything | Nothing. **It can make the whole chain again, and `verify` wouldn't find that** |

**Somebody with the database's own rights can do the same.** They're the operator, or somebody the operator trusts with that. A copy of the database shows who did what. Secrets aren't in it, unless a guest hid one in a [name that it chose](record.md#what-never-gets-in).

**A log doesn't show whether its writer was right.** It only shows that the records still fit together.

## What lost

- **Checkpoints of the server's chain on another computer.** The [observer](../fdir/observer.md) could sign one each minute, and a rewritten log would then show. But only somebody who controls the server can rewrite it, and the threat model counts its accounts as trusted. That leaves a guest that took it over, and such a guest could also write wrong records from then on. It would need another key and a protocol, and each restore would raise an alarm. If the log ever has to convince somebody else, this can [come later](index.md#left-for-later) without a change to the records.
- **A signature by the server.** OCSF has a field for one in each record. But the key would be where the attacker is.
- **A record in the server's chain for each supervisor's latest hash, every minute.** The supervisor's own signature proves the same, with 1,440 fewer records a day for each workload.
- **A tree of hashes,** as in [Certificate Transparency](https://www.rfc-editor.org/rfc/rfc9162.html). It gives a short proof for one record among billions. Here, somebody reads the whole chain in seconds, and the code for a chain is much smaller.

## After a restore

An older backup lacks the records since then. An answer for that time must not say that nothing happened, so the server has to notice.

**The end of a run leaves a mark outside the database.** At a clean end, the server takes no more records from supervisors, and writes `audit.close` as its last record. The number and fingerprint of that record go into a small file in its state folder. At the next start, it compares them with its database and deletes the file:

| At the start | Meaning | What the server does |
| --- | --- | --- |
| The mark fits | The server ended cleanly, and nothing is missing | It goes on |
| No mark, or another number or fingerprint | A crash, or an older database | It writes an [`audit.gap`](writing.md#gaps) from the last time in the database to now, and the chain goes on after it |

- **An older database never has that last record.** The mark shows it even if only supervisors sent records after the backup.
- **An operator who restores the whole folder of a stopped server deletes the mark first.** It would fit the old database. The guide for a restore needs that step.
- **A supervisor can also show the server that something's missing.** It may have deleted records after a receipt that the restored server doesn't know. It shows that receipt. The server takes the chain from there on, and writes an `audit.gap` for the part between. This time stays `unknown`, because the lost records don't come back.

## Tests that have to pass

- Change, delete, and swap records in the server's chain and in a supervisor's. `verify` finds each one, and names the first record that's wrong.
- Cut off the end of a supervisor's chain. Its end is `pending`, and `unknown` later.
- A proxy changes a record or leaves one out, and the server refuses the batch.
- An old receipt arrives, and the supervisor doesn't delete anything because of it.
- A supervisor crashes between two writes, and the worker delivers its file. The server takes every record that a checkpoint covers. A line that's only half there doesn't count.
- Stop the server, put an older copy of its database back, and start it. The log goes on with a gap from the time of that copy to the start. Repeat this with only a supervisor's records between the copy and the stop.
- Stop the server and start it again. There's no gap.
