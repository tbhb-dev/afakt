---
type: Architecture
title: Integrity of the audit log
description: How afakt links audit records, how somebody notices a record that's missing or changed, and what a checkpoint proves. Also against whom it helps.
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
    - ../../../../../../systems/observer.yaml
    - ../../../../../../requirements/audit-chain.yaml
    - ../../../../../../requirements/observer/sign-checkpoint.yaml
    - ../../../../../../requirements/observer/refuse-checkpoint.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Integrity of the audit log

An audit log that somebody can change without a trace answers no question. This page says how a change shows, and who can still hide something. It's for people who review the design, and for people and agents who build it. The whole page is a proposal.

**afakt can't prevent every change to its log.** It runs on computers that belong to the operator, often under the operator's own user. The goal is that a change to the past can't stay secret.

## The chain

**Each writer has a chain of its own.** The server has one for as long as its database exists, and each start of a supervisor begins a new one. In a deployment with more than one server, each server has its own.

- **The writer numbers its records from 1, without a hole,** in `metadata.sequence`. In the server, the transaction that writes the record also gives out the number, as its last step.
- **Each record has the fingerprint of the one before it.** For such links, the Open Cybersecurity Schema Framework (OCSF) has [`attestation_list`](https://schema.ocsf.io/1.10.0/objects/attestation). Its entry has the chain's ID in `chain_uid`, and in `prev_event` the ID and the fingerprint of the record before. The first record of a chain has no `prev_event`.
- **A fingerprint covers the whole record,** in its [fixed form](record.md#the-bytes-of-a-record), and with it the fingerprint before. A change to one record breaks the link of the next one. It's a hash by the Secure Hash Algorithm 256 (SHA-256).
- **A supervisor's chain ends with `audit.close`.**

**The server knows a supervisor's chain before its first record.** Each supervisor makes a key for its chain at the start, and keeps it only in memory. The public half goes to the server with the first request for a certificate. The server writes it into its own log, in `certificates.issue`. From then on, a chain that's missing or has another key shows.

## Checkpoints

**A checkpoint says which number and hash a chain had at a time.** Whoever has one can check later that the records up to it are the same.

| Chain | The hash in it | Who signs the checkpoint | Who keeps it |
| --- | --- | --- | --- |
| A supervisor's | The fingerprint of the latest record | The supervisor, with each write | The server |
| The server's | The [running hash](#the-running-hash) | The [observer](../fdir/observer.md), on another computer | The observer, and the server beside its records |

![The server's chain has records 1 to 3. Record 1 has the public key for the checkpoints that a supervisor signs for its own chain. The observer has signed the number and hash of record 2. Record 3 waits for the next checkpoint.](./checkpoint.d2)

For the server's chain, this happens once a minute, if there's something new:

1. The server takes its latest number, and the fingerprint of each record since the last checkpoint that the observer has confirmed.
2. With its next heartbeat, the [watchdog](../fdir/watchdog.md) sends that. One message has at most 1,000 records, and the rest follows right after.
3. The observer checks that the numbers go on from its own last checkpoint without a hole. If so, it calculates the new running hash, and otherwise it raises an alarm by itself. The server sends a list again if it didn't get an answer. For such a list, the observer calculates from its older checkpoint. If the result is the same as before, it answers again, without an alarm.
4. Then it signs the new checkpoint with the time, and sends it back. After a day, it keeps only the last one of each day.

### The running hash

**The observer calculates a hash of its own over all fingerprints that it has ever got.** For each new one, it takes the SHA-256 over the hash so far, followed by the fingerprint. It starts from zeros.

The fingerprints alone wouldn't be enough. The observer never sees a record, so it can't check whether a new one has the right `prev_event`. Somebody could change a record from this morning and make all later ones again. They would only send the next fingerprint. Once the observer has thrown away the checkpoints of the day, nothing would show that. The running hash still has the old fingerprints in it.

**The observer sees numbers and fingerprints, and never a record.** It knows that the chain only grows. It can't know whether the records in the database still have these fingerprints. `afakt audit verify` finds that out, because it calculates them again from the records, and then the running hash.

## Signs of a change

| What happened | How it shows |
| --- | --- |
| Somebody deleted, changed, or swapped records | The next record's `prev_event` doesn't fit, or the next checkpoint has another hash than `verify` |
| Somebody cut off the end of the server's chain | The observer has a higher number. If it hadn't seen the missing records yet, nothing shows |
| Somebody cut off the end of a supervisor's chain | There's no `audit.close`. Each answer then calls its end `pending` or `unknown` |
| Somebody deleted a supervisor's whole chain | `certificates.issue` in the server's chain names it, and no [`audit.expire`](storage.md#expiry) does |
| Somebody made the server's chain again, with new fingerprints | `verify` gets another running hash than the observer's checkpoints have. If the new chain is shorter than the observer's number, the observer raises an alarm by itself |
| No one ever wrote the record | It doesn't. The [tests](adding-an-action.md#tests) have to prevent that |

**A checkpoint says nothing about the records after it.** Somebody can change those unnoticed. With everything working, they're from about a minute. If the observer is away for a day, they're from a day. `verify` shows the real age.

### When afakt checks

- **At its start, and then once a day,** the server checks its own log. That finds faults, such as a bug, a damaged disk, or a restore. In a [test](storage.md#growth), a Python script read and checked 360,000 records in 3 seconds. The [whole log](storage.md#growth) has 2.2 million.
- **Against somebody who controls the server, that doesn't help,** because it would say that all is well. What helps is [`verify` for an export](reading.md#export) on another computer, with the observer's key. An operator does that when something looks wrong, and from time to time without a reason.

## Against whom this helps

| Who | What they can do | What helps |
| --- | --- | --- |
| A hostile guest, root included | Lie in its [claims](claims.md). Cause thousands of records | It can't write or delete any. Claims have a label, and [limits](writing.md#limits) apply |
| A proxy under the guest's control | Hold records and receipts back | It can't change them. The workload is `pending`, and after 5 minutes without a receipt, its [external connections close](../workloads/network-policies.md#age-limit-of-the-rules) |
| Somebody with a copy of the database | Read the log | It shows who did what. Secrets aren't in it, unless a guest hid one in a [name that it chose](record.md#what-never-gets-in) |
| **A program that runs as the server's user** | Change or delete records in the database file. Act through the server, or lie in its place | `verify` on another computer shows each change up to the observer's last checkpoint. **What it does from then on can be wrong or missing** |
| A worker, or an administrator of its computer | Stop its supervisors, or control them and lie about what they do. Delete records that the server doesn't have yet | The server has everything up to the last receipt. A chain without its end shows |
| Somebody who controls the observer too | Everything | Nothing in afakt |

**The line in bold is the one to expect here.** An agent that a person starts outside a workload runs as that person, and so does the server on a personal computer. Such an agent can open the database file. The chain alone wouldn't help, because a short script can make it again. With the observer's checkpoints, that shows.

- **On a Linux server, run `afakt server` as a user of its own.** Then such an agent can't open the file at all.
- **Keep agents in workloads.** That's what they're for.

**A log doesn't show whether its writer was right.** It only shows that nobody changed the records later.

## With one computer only

Then there's no observer, and `verify` says `unconfirmed`. That finds a damaged disk or a careless change, and nobody who knows what they're doing. A second computer helps against that. A bucket on the internet with a lock against deletion would do the same, and [waits](index.md#left-for-later) until somebody needs it.

## What lost

- **A signature by the server.** OCSF has a field for one in each record. But the key would be where the attacker is.
- **Only the fingerprint of the latest record in the observer's checkpoints.** The section about the [running hash](#the-running-hash) has the reason.
- **A record in the server's chain for each supervisor's latest hash, every minute.** The supervisor's own signature proves the same, with 1,440 fewer records a day for each workload.
- **A tree of hashes,** as in [Certificate Transparency](https://www.rfc-editor.org/rfc/rfc9162.html). It gives a short proof for one record among billions. Here, somebody reads the whole chain in seconds, and the code for a chain is much smaller.

## After a restore

An older backup has a lower number than the observer. At its start, the server gets the last checkpoint from the observer through the watchdog. If its own chain is behind, or has another hash there, it does this:

1. It ends the old chain at that point, and begins a new one. The first record is an `audit.gap` with the number and the running hash that the observer knew.
2. The observer raises its alarm. An operator confirms that there was a restore, and the observer accepts the new chain.

If the observer doesn't answer, the server starts anyway, and can't know that the backup is old. It does all this once the checkpoint arrives. Until that time, `verify` says `unconfirmed`.

A running supervisor may have deleted records after a receipt that the restored server doesn't know. It shows that receipt. The server takes the chain from there on, and writes an `audit.gap` for the part between. This time stays `unknown`, because the lost records don't come back.

## Tests that have to pass

- Change, delete, and swap records in the server's chain and in a supervisor's. `verify` finds each one, and names the first record that's wrong.
- Cut off the end of the server's chain, once before the observer's last checkpoint and once after it. `verify` finds the first cut. For the second one, it only confirms the log up to the checkpoint.
- Cut off the end of a supervisor's chain. Its end is `pending`, and `unknown` later.
- Change a record, and make all later ones again. Let the server go on from there for two days, so that the observer keeps only one checkpoint for each. `verify` still fails.
- Change an old record, and leave the fingerprints for the observer as they were. The observer signs the next checkpoint, and `verify` still finds the record.
- Send the observer a lower number, another fingerprint for a number that it has, and a list that leaves out a record. It raises an alarm each time.
- Send it the same list twice, as after a lost answer. It answers both times, and doesn't raise an alarm.
- The observer is away for an hour. `verify` shows that age, and the first checkpoint afterward covers everything.
- A proxy changes a record or leaves one out, and the server refuses the batch.
- An old receipt arrives, and the supervisor doesn't delete anything because of it.
- A supervisor crashes between two writes, and the worker delivers its file. The server takes every record that a checkpoint covers. A line that's only half there doesn't count.
- Restore an old backup. The log continues with a gap. If the observer was away, that gap comes once it's back.
