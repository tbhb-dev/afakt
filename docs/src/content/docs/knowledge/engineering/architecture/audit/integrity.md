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
sidebar: {label: Integrity, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Integrity of the audit log

An audit log that somebody can change without a trace answers no question. This page says how a change shows, and who can still hide something. It's for people who review the design, and for people and agents who build it. The whole page is a proposal.

**afakt can't prevent every change to its log.** It runs on computers that belong to the operator, often under the operator's own user. The goal is that a change to the past can't stay secret.

## The chain

**Each writer has a chain of its own.** The server has one for as long as its database exists, and each start of a supervisor begins a new one. In a deployment with more than one server, each server has its own.

- **The writer numbers its records from 1, without a hole,** in `sequence`. In the server, the transaction that writes the record also gives out the number, as its last step.
- **Each record has a hash that also covers the ones before it.** It's the Secure Hash Algorithm 256 (SHA-256) over the hash of the record before, followed by the hash of this record's bytes. The first record of a chain starts from zeros.
- **A supervisor's chain ends with `audit.close`.**

**The server knows a supervisor's chain before its first record.** Each supervisor makes a key for its chain at the start, and keeps it only in memory. The public half goes to the server with the first request for a certificate. The server writes it into its own log, in `certificates.issue`. From then on, a chain that's missing or has another key shows.

## Checkpoints

**A checkpoint says which number and hash a chain had at a time.** Whoever has one can check later that the records up to it are the same.

| Chain | Who signs the checkpoint | Who keeps it |
| --- | --- | --- |
| A supervisor's | The supervisor, with each write | The server |
| The server's | The [observer](../fdir/observer.md), on another computer | The observer, and the server beside its records |

![The server's chain has records 1 to 3. Record 1 has the public key for the checkpoints that a supervisor signs for its own chain. The observer has signed the number and hash of record 2. Record 3 waits for the next checkpoint.](./checkpoint.d2)

For the server's chain, this happens once a minute, if there's something new:

1. The server takes its latest number and hash. It adds the hash of each record since the last checkpoint that the observer has confirmed.
2. With its next heartbeat, the [watchdog](../fdir/watchdog.md) sends that. One message has at most 1,000 records, and the rest follows right after.
3. The observer starts from its own last checkpoint, and calculates the new hash from the list. If the result fits, the new records continue the old ones. Otherwise, it raises an alarm by itself.
4. Then it signs the new checkpoint with the time, and sends it back. After a day, it keeps only the last one of each day.

**The observer sees numbers and hashes, and never a record.** It knows that the chain only grows. It can't know whether the records in the database still have these hashes. `afakt audit verify` finds that out, because it calculates them again from the records.

## Signs of a change

| What happened | How it shows |
| --- | --- |
| Somebody deleted, changed, or swapped records | `verify` gets another hash than the one in the next checkpoint |
| Somebody cut off the end of the server's chain | The observer has a higher number. If it hadn't seen the missing records yet, nothing shows |
| Somebody cut off the end of a supervisor's chain | There's no `audit.close`. Each answer then calls its end `pending` or `unknown` |
| Somebody deleted a supervisor's whole chain | `certificates.issue` in the server's chain names it, and no [`audit.expire`](storage.md#expiry) does |
| Somebody made the server's chain again, with new hashes | `verify` gets other hashes than the observer's checkpoints have. If the server goes on from the new hash, the observer raises an alarm by itself |
| No one ever wrote the record | It doesn't. The [tests](adding-an-event.md#tests) have to prevent that |

**A checkpoint says nothing about the records after it.** Somebody can change those unnoticed. With everything working, they're from about a minute. If the observer is away for a day, they're from a day. `verify` shows the real age.

### When afakt checks

- **At its start, and then once a day,** the server checks its own log. That finds faults, such as a bug, a damaged disk, or a restore. In a test, it read and checked 360,000 records in half a second. The [whole log](storage.md#growth) has 2.2 million.
- **Against somebody who controls the server, that doesn't help,** because it would say that all is well. What helps is [`verify` for an export](reading.md#export) on another computer, with the observer's key. An operator does that when something looks wrong, and from time to time without a reason.

## Against whom this helps

| Who | What they can do | What helps |
| --- | --- | --- |
| A hostile guest, root included | Lie in `claims`. Cause thousands of records | It can't write or delete any. Claims have a label, and [limits](writing.md#limits) apply |
| A proxy under the guest's control | Hold records and receipts back | It can't change them. The workload is `pending`, and after 5 minutes without a receipt, its [external connections close](../workloads/network-policies.md#age-limit-of-the-rules) |
| Somebody with a copy of the database | Read the log | It has no secrets, but shows who did what |
| **A program that runs as the server's user** | Change or delete records in the database file. Act through the server, or lie in its place | `verify` on another computer shows each change up to the observer's last checkpoint. **What it does from then on can be wrong or missing** |
| A worker, or an administrator of its computer | Stop its supervisors, or control them and lie about what they do. Delete records that the server doesn't have yet | The server has everything up to the last receipt. A chain without its end shows |
| Somebody who controls the observer too | Everything | Nothing in afakt |

**The line in bold is the one to expect here.** An agent that a person starts outside a workload runs as that person, and so does the server on a personal computer. Such an agent can open the database file. The chain alone wouldn't help, because a short script can calculate it again. With the observer's checkpoints, that shows.

- **On a Linux server, run `afakt server` as a user of its own.** Then such an agent can't open the file at all.
- **Keep agents in workloads.** That's what they're for.

**A log doesn't show whether its writer was right.** It only shows that nobody changed the records later.

## With one computer only

Then there's no observer, and `verify` says `unconfirmed`. That finds a damaged disk or a careless change, and nobody who knows what they're doing. A second computer helps against that. A bucket on the internet with a lock against deletion would do the same, and [waits](index.md#left-for-later) until somebody needs it.

## What lost

- **A signature by the server,** because the key is where the attacker is.
- **A record in the server's chain for each supervisor's latest hash, every minute.** The supervisor's own signature proves the same, with 1,440 fewer records a day.
- **A tree of hashes,** as in [Certificate Transparency](https://www.rfc-editor.org/rfc/rfc9162.html). It gives a short proof for one record among billions. Here, somebody reads the whole chain in seconds, and the code for a chain is much smaller.

## After a restore

An older backup has a lower number than the observer. At its start, the server gets the last checkpoint from the observer through the watchdog. If its own chain is behind, or has another hash there, it does this:

1. It ends the old chain at that point, and begins a new one. The first record is an `audit.gap` with the number and the hash that the observer knew.
2. The observer raises its alarm. An operator confirms that there was a restore, and the observer accepts the new chain.

If the observer doesn't answer, the server starts anyway, and can't know that the backup is old. It does all this once the checkpoint arrives. Until that time, `verify` says `unconfirmed`.

A running supervisor may have deleted records after a receipt that the restored server doesn't know. It shows that receipt. The server takes the chain from there on, and writes an `audit.gap` for the part between. This time stays `unknown`, because the lost records don't come back.

## Tests that have to pass

- Change, delete, and swap records in the server's chain and in a supervisor's. `verify` finds each one, and names the first record that's wrong.
- Cut off the end of the server's chain, once before the observer's last checkpoint and once after it. `verify` finds the first cut. For the second one, it only confirms the log up to the checkpoint.
- Cut off the end of a supervisor's chain. Its end is `pending`, and `unknown` later.
- Make the whole chain again after a change. `verify` with the observer's checkpoints fails. If the server sends a hash of the new chain, the observer refuses it.
- Change an old record, and leave the hashes for the observer as they were. The observer signs the next checkpoint, and `verify` still finds the record.
- Send a checkpoint with a lower number, and one with another hash for the same number. Send one whose list leaves out a record, too. The observer raises an alarm each time.
- The observer is away for an hour. `verify` shows that age, and the first checkpoint afterward covers everything.
- A proxy changes a record or leaves one out, and the server refuses the batch.
- An old receipt arrives, and the supervisor doesn't delete anything because of it.
- A supervisor crashes between two writes, and the worker delivers its file. The server takes every record that a checkpoint covers. A line that's only half there doesn't count.
- Restore an old backup. The log continues with a gap. If the observer was away, that gap comes once it's back.
