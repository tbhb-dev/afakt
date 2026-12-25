---
type: Architecture
title: Record and effect
description: What comes first in each branch of a call, the record or its effect, what happens when a record can't be written, and how records get from a worker's computer to the server.
x-afakt-id: 01manga4z1et4a7dcnem2b2j6w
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
sidebar: {label: Record and effect, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Record and effect

If actions can happen without a record, the log has holes. But if every action waits for one, a full disk could keep somebody from stopping an agent. This page says what waits, and what doesn't. It's for people and agents who build a part of afakt that acts. The whole page is a proposal.

## One rule for each branch

**Giving waits for the record. Taking away never does.**

A call can end in more than one way, such as a refusal or a dry run. Each of these ways is a **branch**. What happens in the branch decides about its record, and not the name of the operation.

| The branch | Records | Order | If the writer can't store the record |
| --- | --- | --- | --- |
| **Does nothing** | None | | |
| **Refuses** | One | Effect first | It's refused anyway |
| **`after`**: ends something that runs or is valid, or finds out what has happened already | One | Effect first | It has happened anyway |
| **`change`**: only changes rows in the server's database | One | Together | Neither happens |
| **`hand-over`**: gives somebody a right or a value, or shows private content. There's no result to wait for | One | Record first | It fails with `audit-unavailable` |
| **`act`**: does something outside the database, and has a result later | An [intent and an outcome](record.md#intent-and-outcome) | Record first | The same. A missing outcome never holds anything up |

**Together** means one transaction for both. With **Record first**, the effect starts once the record is safe on disk. Safe means that the system has confirmed the write, and not only taken it.

**Each event has one kind**: `after`, `change`, `hand-over`, or `act`. [Audited events](events.md#by-area) lists them. The kind is for the branch in which the action happens. A refusal follows its own row in the table, for every event. For example, a permitted `workloads.exec` has an intent before the command and an outcome after it. If a rule refuses the command, there's one record, after the refusal.

### Kind of a new event

Take the first question with a yes:

1. Does it end something, or has it happened already? **`after`.**
2. Does it change nothing but the server's own database? **`change`.**
3. Does somebody get something, and is that all? **`hand-over`.** Nobody can take back what somebody has seen.
4. Anything else is an **`act`.**

`audit.read` is the one exception. It shows something, and still is `after`, because the log matters most when something is broken.

### Branches that do nothing

These have no record, whatever the operation:

- a call with a mistake in it, or for something that doesn't exist, because nobody decided anything,
- a dry run,
- a change that finds everything as it should be already,
- an answer from memory, such as a profile whose secret the server has loaded,
- an ordinary read.

### Branches of a stream

- **The start** is where the check happens. Its kind decides, as for any call. The start of a preview is an `act`, and that of a command's output a `hand-over`.
- **The end** writes the outcome, if the start was an `act`. Otherwise, it doesn't have a record.
- **A client that connects again** makes a new call. afakt checks it again, and writes the same record as for the first one.

### Cases that look different

| Case | Rule |
| --- | --- |
| A failed sign-in, or a `reveal` without proof | A refusal |
| A person says no to a tool call | A refusal. The tool doesn't run, even if afakt can't store the answer. A yes is a `change` |
| A new rule, also a stricter one | A `change`. It counts once the server has saved it, and afakt doesn't try to find out whether it only narrows something. With the database down, an operator can use the egress block or the quarantine |
| A published port that follows a program to a new socket | A `change`, because it opens something. Without the record, it doesn't open |
| A connection that closes | The outcome of its `act`, so it never waits |

## Effect first

**The server ends the thing in its own memory and at the worker.** Then it changes the database, with the record in the same transaction.

If the database is what's broken, the server keeps both and tries again. The command fails with `not-saved`, so that nobody takes it for done. What happens if the server restarts before that?

| What ended | After the restart |
| --- | --- |
| A workload, also by a quarantine | It stays ended, because the supervisor and the worker have it on their own disk |
| A secret | It stays ended, because the server has [deleted the value](../secrets/rotation.md#deletion) from the secret store |
| Anything else, such as a session, a token, a share, or the network of a workload | It works again. The error of the command says that, and asks for another try |

**Deleting data isn't the same as ending something.** `afakt workload delete` ends the virtual machine at once. Its disks go only after the record is there, because the [evidence](../workloads/containment.md#forensic-data) goes with them.

## Trying again

A workflow can run a step twice, for example after a crash.

- **That doesn't make a second record.** The workflow picks the record's ID, and the second try finds the record of the first one. If the contents differ, the server refuses it and reports a fault.
- **The ID doesn't prevent a second effect.** An intent without an outcome means that nobody knows. The step then has to look first. For a push, it reads the branch on GitHub, and for a pull request, it searches by the branch. It repeats the effect only if the first one didn't happen. A command never runs again, because there's no place to look.

## Who writes

| Program | Writes | Where |
| --- | --- | --- |
| `afakt server` | Everything that it decides or does | Its database |
| `afakt-workload`, the supervisor | Name lookups, connections, violations, and a quarantine that it starts by itself | A file on its computer, then the server's database |

**Nobody else does.** A worker reports results, and the server writes them. The server also records the requests of the `afakt` command. `afakt-workload-proxy` reads the guest's data, so a guest could control it. A guest can't write a record or stop one. It can only cause thousands of them, and [limits](#limits) stop that.

| Program | May do with a supervisor's records |
| --- | --- |
| Supervisor | Add to its own chain, and sign it |
| Proxy | Pass it on. It can hold records back, and can't change them |
| Worker | Deliver the file of a workload that the server has placed on it |
| Server | Check the signature, store the records, and confirm them |

## From a supervisor to the server

![The supervisor writes the intent and a checkpoint into its file, and then connects. With the connection still open, it sends the signed records through the proxy to the server. A signed receipt comes back. The outcome takes the same way later.](./path.d2)

1. **The supervisor writes the intent to its file,** and waits until it's on disk. This is the same for a worker beside the server and for one far away. The answer never depends on the network. Each write ends with a [checkpoint](integrity.md#checkpoints), a signed line with the latest number and hash, and the time. Even after a crash, the file has a signature for each complete write. Without new records, the supervisor writes a checkpoint once a minute.
2. **It connects.** At the end, it writes the outcome.
3. **Once a second, it sends what's new** over the [supervisor connection](../workloads/network-egress.md#supervisor-connection). It doesn't wait for a connection to close.
4. **The server checks the signature and the numbers.** If they fit, it stores everything in one transaction. It ignores records that it has already. After the commit, it sends a receipt, signed like the [rules](../workloads/network-policies.md#rules-for-a-running-workload). It has the latest number that the server has stored, with all before it, and the hash.
5. **Only a receipt lets the supervisor delete records.** An answer without a valid signature doesn't count.

**The file outlasts the workload's folder.** The worker keeps a folder of its own for the files of all workloads, and a `delete` leaves that alone. After the supervisor has ended, the worker sends what's left, and gets the receipt. The checkpoints in the file show that the worker hasn't changed anything.

**A message queue on the path lost.** It would be one more place that can lose records, and the supervisor would still have to wait for the database's receipt.

**If a fire destroys a computer, nobody gets the records that it hasn't sent.** With a working connection, those are from about the last second. To avoid that, each connection would have to ask the server first. Then all traffic would stop whenever the server is away.

### Cost of a sync

On Linux, a sync to disk took 0.4 ms in one test and 6 ms in another, on different disks (the median of 300 each). Without it, opening a connection took [less than 2 ms](../workloads/network-policies.md#cedar). Connecting to a site on the internet often takes longer than both together. Connections that start together share one sync.

Nobody has measured a Mac yet. To do that, append 1 KB to a file and call `F_FULLFSYNC`, 300 times, on each kind of Mac that runs workloads.

### A worker without a connection

| Time | What happens |
| --- | --- |
| At once | Running workloads go on. Records collect in the file. Model requests and other internal names fail. Each answer from the log [says](reading.md#coverage) until when it knows this workload |
| After 5 minutes | The [rules expire](../workloads/network-policies.md#age-limit-of-the-rules). All external connections close, and new ones fail |
| After an hour | Only refusals still make records, at most 101 a minute. That's up to 4 MB an hour, and the file has room for about 15 hours of it |
| The connection is back | The supervisor or the worker sends everything in order. Each record has the writer's time, and the server adds its own |
| After 7 days (proposed), or once an operator removes the worker | The server writes an `audit.gap` for the chain, and calls the time since its last checkpoint `unknown` |
| The file comes back after that | The server takes it like any other, because its numbers and signatures still fit. The time becomes `known`, and a second `audit.gap` closes the first one |

## Limits

| Limit | Value (proposed) | Over it |
| --- | --- | --- |
| Connections of one workload in an hour | 10,000 | New ones wait, and an operator sees a warning |
| [Refusals](events.md#refusals) with a record of their own | 100 different ones a minute for each actor | One record with a count |
| Size of one record | 8 KiB | The writer refuses the action, and reports a fault |
| The supervisor's file | 60 MiB | New connections fail with `audit-unavailable` |
| Its reserve, for whatever ends | 4 MiB more, taken from the disk at the start | An `audit.gap` |
| Records that the server keeps in memory while its database is down | 10,000, all from Effect first | An `audit.gap` |

- **The supervisor measures the file,** and doesn't rely on an average. In a [test](storage.md#growth), a connection with its lookup took 1.6 KB, so 10,000 of them need 16 MB. With the longest names and paths, a hostile guest fills the file sooner. Then only its own connections fail.
- **The reserve has room for about 6,000 refusals or 11,000 outcomes** of the usual size.
- **The worker counts the 64 MiB with the disk that a workload needs,** so it doesn't start one without the room. Other programs can still fill the disk. The reserve is there for that.
- **The server takes one batch from each supervisor, and then the next,** so a busy one doesn't delay the others.

## Gaps

**A gap is a record too.** When something happened without its record, the writer adds an `audit.gap` as soon as it can write again. It has the start, the end, the reason, and the number of missing records if the writer knows it. It never invents them. A new gap raises an alarm, because it's either a fault or somebody's work.

An action that failed with `audit-unavailable` isn't a gap, because it didn't happen. The server's log has it.

**After a crash, the server can't know whether something is missing.** It keeps the time once a minute, also without new records. If its last end wasn't clean, the time from then to the start counts as `unknown`.

## When something fails

Each row becomes a [fault page](/knowledge/engineering/faults/) together with the code that handles it.

| Fault | What an operator sees | What still works | What to do |
| --- | --- | --- | --- |
| The server can't write to its database, or a sync fails | New work fails with `audit-unavailable`, and an alarm | `stop`, `kill`, `delete` for the virtual machine, the egress block, the quarantine, refusals. Running connections, and new ones for up to 5 minutes | Free some space, or start the database. Repeat only what failed with `not-saved` |
| A supervisor's file is full, or the disk is | Its new connections fail, and an alarm | Open connections, stops, and their records in the reserve | Free the disk, or end the workload |
| The reserve is full too | Later, a gap with a count | Stops | The same |
| The supervisor waits 5 minutes for a receipt | The workload is `pending` in each answer. Its external connections close | Stops through the worker | Look at the connection. If other workloads on the computer have none either, look at the computer |
| The server refuses a batch, because a number, hash, or signature doesn't fit | An alarm with the workload and the first number that's wrong | The workload, until its rules expire | Quarantine the workload, and keep the file. Somebody may have changed it |
| A supervisor has ended, and its file is still there | `pending`, with the worker's name | Everything | Start the worker, which then sends the file by itself |
| The worker doesn't come back | `pending`, and `unknown` after 7 days | Everything elsewhere | Bring back its disk, or remove the worker |
| The observer is silent | `observer-silent` after an hour. `verify` shows how old the last checkpoint is | The log | Repair the observer. The next checkpoint covers the time between |
| The observer refuses a checkpoint | The observer's own alarm | The log | After a [restore](integrity.md#after-a-restore), confirm it. Otherwise, treat it as a break-in |
| `verify` finds a change | An alarm with the first wrong record | The log goes on | Compare it with the last export. Treat it as a break-in, unless a disk has a fault |
| The daily expiry fails | A warning once the log is over its limit | Everything | Repair the database. The next day's run catches up |

**No setting turns the refusal off.** If the server can't write the log, somebody has to repair that.

## Open questions

- **Which actions fail without a record, and what can wait?** Recommendation: whatever gives something fails. An end, a refusal, and an outcome go ahead, and their records wait in the reserve or in memory. Beyond that, afakt only counts them. The softest choice is to let connections go on without a record too. Then a full disk wouldn't stop a build, but a workload that fills the disk could hide where it sends data.
- **Does a connection wait for the disk?** Recommendation: yes, after a measurement on a Mac. The supervisor could also start the sync and the connection together, and hold back the guest's bytes until both have finished. That's more complex, and only makes sense if a sync takes more than 10 ms.
