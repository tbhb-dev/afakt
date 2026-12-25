---
type: Architecture
title: Integrity of the audit log
description: How afakt links audit records, and how somebody notices a record that's missing, changed, or in the wrong place. Also against whom that helps.
x-afakt-id: 01manga4zjf6d9apprpbxkhzaz
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:26:06Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T02:26:06Z"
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

- **The writer numbers its records from 1, without a gap,** in `sequence`.
- **Each record has the hash of the one before it,** in `previous_hash`. It's the Secure Hash Algorithm 256 (SHA-256) over the exact bytes of that record. The first record has a zero there, and names the workload or the server.
- **A supervisor's chain ends with `audit.close`.** Without that, the server ends it with a [gap](writing.md#gaps).
- **Once a minute, the server writes the latest number and hash of each supervisor's chain into its own,** as `audit.heads`. From then on, the server's latest hash covers them too.

The server gives out the next number inside the transaction that writes the record, as its last step. If the transaction fails, the number isn't used.

## The checkpoint

**A checkpoint says which hash the server's chain has at its latest number.** The chain's ID is in it too. Anybody with an old one can check later that the records up to it haven't changed.

![Records 1 to 4 of the server's chain, each with the hash of the one before it. Record 3 is an audit.heads record with the latest hash of a supervisor's chain. The checkpoint has the number and hash of record 4. The observer on another computer keeps it.](./checkpoint.d2)

1. Once a minute, if there's something new, the server makes a checkpoint.
2. With its next heartbeat, the [watchdog](../fdir/watchdog.md) sends it to the [observer](../fdir/observer.md).
3. On the other computer, the observer compares it with the last one. The number must not go down, and the same number must have the same hash. Otherwise, it raises an alarm by itself. A new chain raises one too.
4. If they fit, the observer stores the checkpoint with the time, and sends back its signature over both. After a day, it keeps only the last one of each day.
5. Signed checkpoints go into the database, beside the records. An [export](reading.md#export) contains them.

The observer sees a number and a hash. It never gets a record.

## Signs of a change

| What happened | How it shows |
| --- | --- |
| Somebody deleted a record from the middle | A number is missing, and the next record's `previous_hash` doesn't fit |
| Somebody changed a record | Its hash doesn't fit the next one |
| Somebody swapped two records | The same |
| Somebody cut off the end of the server's chain | The observer has a higher number |
| Somebody cut off the end of a supervisor's chain | It has no `audit.close`, or the server's `audit.heads` has a higher number |
| Somebody made the whole chain again, with new hashes | The observer's checkpoints don't fit |
| No one ever wrote the record | The chain can't show that. [Cross-checks](#cross-checks) find some of it |

### Cross-checks

`afakt audit verify` also compares the log with the rest of the database. Each launch, secret version, version of the rules, command, and published port needs the record that began it. Each model request needs its grant. For GitHub, a commit that afakt has signed needs its `forge.commit`.

A gap there means that a part of afakt forgot its record, or that somebody took a way around it.

### When afakt checks

- **At its start, and then once a day,** the server checks its own log. That finds faults, such as a bug, a damaged disk, or a restore. Reading and checking 300,000 records took 1.6 seconds in a test. At that speed, the [whole log](storage.md#growth) needs about 15 seconds.
- **That doesn't help against a server that somebody controls,** because it would say that all is well. A check that counts runs [on another computer](reading.md#export), with an export and the observer's own list of checkpoints.

## Against whom this helps

| Who | What they can do | What helps |
| --- | --- | --- |
| A hostile guest, root included | Lie in `claims`. Cause thousands of records | It can't write or delete any. Claims have a label, and [limits](writing.md#limits) apply |
| A proxy under the guest's control | Hold records and receipts back | It can't change them, because of the signatures. If a record waits 5 minutes for its receipt, the supervisor [closes the external connections](../workloads/network-policies.md#age-limit-of-the-rules), as with rules that are too old |
| Somebody with a copy of the database | Read the log | It has no secrets, but shows who did what |
| **A program that runs as the server's user** | Change the database file with its triggers, and calculate a new chain. Act through the server | Everything before the last checkpoint is safe, because the observer has it. **What it does from then on can be wrong or missing** |
| Somebody who controls the server's process | The same, and also send false checkpoints | The same |
| A worker, or an administrator of its computer | Stop its supervisors, and lie about what they do from now on. Delete records that the server doesn't have yet | The server has everything up to about the last second. A chain without its end shows |
| Somebody who controls the observer too | Everything | Nothing in afakt |

**The line in bold is the one to expect here.** An agent that a person starts outside a workload runs as that person, and so does the server on a personal computer. Such an agent can open the database file. The chain alone wouldn't help, because a short script can calculate it again. With the observer, that shows.

- **On a Linux server, run `afakt server` as a user of its own.** Then such an agent can't open the file at all.
- **Keep agents in workloads.** That's what they're for.

**A log doesn't show whether its writer was right.** It only shows that nobody changed the records later.

## What lost

| | Notices a changed or missing record in the middle | Notices a cut at the end | Helps against a program with the server's rights |
| --- | --- | --- | --- |
| Hash chain alone | Yes | No | No. It makes a new chain |
| Chain, and checkpoints signed by the server | Yes | Only if somebody keeps the checkpoints elsewhere | No. It can use the server's key too |
| **Chain, and checkpoints on another computer** | Yes | Yes, up to the last minute | Yes, for everything before it took over |
| A public log | Yes | Yes | The same |

**A signature by the server lost,** because the key is where the attacker is. The one that counts is the observer's. In the [design for witnesses](https://github.com/C2SP/C2SP/blob/036496465e60816d209d67dbf550e5f3d7c79d81/tlog-witness.md) of public logs, a witness does the same: it signs a checkpoint only if it fits the last one that it saw. CloudTrail, the audit log of Amazon Web Services (AWS), [signs a digest file every hour](https://docs.aws.amazon.com/awscloudtrail/latest/userguide/cloudtrail-log-file-validation-intro.html). That works because Amazon has the key, and the customer has the files.

**A tree of hashes lost,** as in [Certificate Transparency](https://www.rfc-editor.org/rfc/rfc9162.html). With it, a short proof shows that one record is in a log with billions. Here, somebody reads the whole chain in seconds, and the code for a chain is much smaller.

**Changing keys lost.** The journal of `systemd` [seals its files](https://www.freedesktop.org/software/systemd/man/latest/journalctl.html) every 15 minutes with a new key, and a person keeps a second key elsewhere for checking. That works without a second computer. But only a person with the key can check, and nobody would notice anything until then.

## Place of the checkpoints

| Setup | Place |
| --- | --- |
| More than one computer | The observer |
| One computer | A bucket with a lock, such as Amazon S3 with [Object Lock](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html) in compliance mode, where not even the account's owner can delete something before its time. Without one, `afakt audit verify` says that it checked the chain only |

**A [public log](https://docs.sigstore.dev/logging/overview/)** would take checkpoints too. Its entries stay forever and everybody can read them. They'd show when this deployment works and how much. afakt would also depend on a service of somebody else. For one operator, the second computer proves enough: the only person who has to believe the log is also the one who runs that computer.

## Without the observer

The server goes on, and sends the latest checkpoint when the observer is back. That one covers everything since the last one. Until then, a change to the newest records wouldn't show. After an hour, the usual fault [`observer-silent`](../fdir/observer.md#who-watches-the-observer) tells the operator.

## After a restore

An older backup has a lower number than the observer. At its start, the server gets the last checkpoint from the observer. If its own chain is behind, it does this:

1. It ends the old chain at that point, and begins a new one. The first record is an `audit.gap` with the number and the hash that the observer knew.
2. The observer raises its alarm. An operator confirms that there was a restore.

The lost records don't come back, but the log shows that they existed.

## Tests that have to pass

- Change, delete, and swap records, and cut off the end, in the server's chain and in a supervisor's. `verify` finds each one, and names the first record that's wrong.
- Make the whole chain again after a change. `verify` with the observer's checkpoints fails.
- Send a checkpoint with a lower number, and one with the same number and another hash. The observer raises an alarm.
- A proxy changes a record or leaves one out, and the server refuses the batch.
- An old receipt arrives, and the supervisor doesn't delete anything because of it.
- Restore an old backup. The log continues with a gap, and not as if nothing had happened.

## Open questions

- **Does the latest hash leave afakt?** Recommendation: only to the observer, on the operator's own second computer. A public log would also convince other people, whom nobody has to convince yet.
- **How often does it go there?** Recommendation: once a minute, with the heartbeat that afakt plans anyway. Whoever takes over the server can change at most the last minute.
