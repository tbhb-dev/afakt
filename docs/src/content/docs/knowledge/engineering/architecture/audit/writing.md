---
type: Architecture
title: Record and effect
description: What comes first in each branch of a call, the record or its effect, what happens when a record can't be written, and how records get from a host to the server.
x-afakt-id: 01manga4z1et4a7dcnem2b2j6w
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
sidebar: {label: Record and effect, order: 4}
x-afakt-paths:
  - internal/modules/audit/
  - internal/adapter/outbound/store/records/audit.go
  - internal/domain/secret/audit.go
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/server/audit-before-access.yaml
    - ../../../../../../requirements/server/audit-with-the-change.yaml
    - ../../../../../../requirements/server/audit-never-delays-end.yaml
    - ../../../../../../requirements/server/audit-gap.yaml
    - ../../../../../../requirements/supervisor/audit-gap.yaml
    - ../../../../../../requirements/supervisor/audit-before-connection.yaml
    - ../../../../../../requirements/supervisor/audit-until-receipt.yaml
    - ../../../../../../requirements/supervisor/audit-silent-server.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Record and effect

If actions can happen without a record, the log has holes. But if every action waits for one, a full disk could keep somebody from stopping an agent. This page says what waits, and what doesn't. It's for people and agents who build a part of afakt that acts. The whole page is a proposal.

## One rule for each branch

**Giving waits for the record. Taking away never does.**

A call can end in more than one way, such as a refusal or a dry run. Each of these ways is a **branch**. What happens in it decides about the record, and not the name of the operation.

| The branch | Records | Order | If the writer can't store the record |
| --- | --- | --- | --- |
| **Does nothing** | None | | |
| **Refuses** | One | Effect first | It's refused anyway |
| **`after`**: ends something that runs or is valid, or finds out what has happened already | One | Effect first | It has happened anyway |
| **`change`**: only changes rows in the server's database | One. A long list can have [more than one part](#limits), each in a record of its own | Together | Neither happens |
| **`hand-over`**: gives somebody a right or a value, or shows private content. There's no result to wait for | One | Record first | It fails with `audit-unavailable` |
| **`act`**: does something outside the database, and has a result later | An [intent and an outcome](record.md#intent-and-outcome) | Record first | The same. A missing outcome never holds anything up |

**Together** means one transaction for both. With **Record first**, the effect starts once the record is safe on disk. Safe means that the system has confirmed the write, and not only taken it.

**Each action has one kind**: `after`, `change`, `hand-over`, or `act`. [Audited actions](actions.md#by-area) lists them.

One call can write records of more than one action. Each then follows its own kind.

### Kind of a new action

Take the first question with a yes:

1. Does it end something that runs, or somebody's access? Or has it happened already? **`after`.**
2. Does it change nothing but the server's own database? **`change`.**
3. Does somebody get something, and is that all? **`hand-over`.** Nobody can take back what somebody has seen.
4. Anything else is an **`act`.**

`audit.read` is the one exception. It shows something, and still is `after`, because the log matters most when something is broken.

### Branches that do nothing

These have no record, whatever the operation:

- a call with a mistake in it, or for something that doesn't exist, because nobody decided anything,
- a dry run,
- a change that finds everything as it should be already,
- an ordinary read.

### Cases that look different

| Case | Rule |
| --- | --- |
| A failed sign-in, or a `reveal` without proof | A refusal |
| A person says no to a tool call | A refusal. The tool doesn't run, even if afakt can't store the answer. A yes is a `change` |
| A new rule, also a stricter one | A `change`. It counts once the server has saved it. afakt doesn't try to find out whether it only narrows something, because that isn't reliable. With the database down, an operator can use the egress block or the quarantine |
| Deleting a task or conversation | A `change` (proposed), because it destroys the [record of what its internal agent did](actions.md#life-of-a-workload). The audit record covers the task or conversation and its internal agent's records in one transaction. The stored content goes after the transaction has committed |
| Deleting a setting, such as an LLM profile | A `change`, like any other edit. To end the use of a secret at once, delete the secret |
| A published port that follows a program to a new socket | The old one closes at once. Opening the new one is a `change`. Without the record, it doesn't open |

## Effect first

**The server ends the thing in its own memory and at the worker.** From then on, each check says no. Then it changes the database, with the record in the same transaction.

If the database is what's broken, the server keeps both and tries again. The command fails with `not-saved`, and says what a restart would bring back:

| What ended | After the restart |
| --- | --- |
| A workload, also by a quarantine | It stays ended, because the supervisor and the worker have it on their own disk |
| A secret | It stays ended if the server could [delete the value](../secrets/rotation.md#deletion). If the secret store failed too, it works again |
| Anything else, such as a session, a token, a share, or the network of a workload | It works again, and somebody has to end it once more |

**Deleting data isn't the same as ending something.** `afakt workload delete` ends the virtual machine at once. Its disks stay until the record is in the database, because the [evidence](../workloads/containment.md#forensic-data) goes with them.

## Trying again

A workflow can run a step twice, for example after a crash.

- **That doesn't make a second record.** The workflow picks the record's ID, and the second try finds the record of the first one. If the contents differ, the server refuses it and reports a fault. The time and the number may differ, because the writer adds them.
- **The ID doesn't prevent a second effect.** The step first has to look whether the first one happened. For a push, it reads the branch on GitHub, and for a pull request, it searches by the branch. If it can't tell, it doesn't try again, and the action stays `unknown`. That's always so for a command.

## Who writes

| Program | Writes | Where |
| --- | --- | --- |
| `afakt server` | Everything that it decides or does | Its database |
| `afakt-workload`, the supervisor | Name lookups, connections, violations, and a quarantine that it starts by itself | A file on its computer, then the server's database |

**Nobody else does.** A worker reports results, and the server writes them. The [actor](record.md#the-actor) of such an outcome is the worker, so nobody takes its report for something that the server saw. A guest can't write a record or stop one, unless it takes over its proxy, which gives the content of new ones. Without that, all it can do is cause thousands of records, and [limits](#limits) stop that.

| Program | May do with a supervisor's records |
| --- | --- |
| Supervisor | Number them in its own chain, then store and send them. It doesn't sign anything |
| `afakt-workload-proxy` | Give the content of a record. It never numbers, stores, or sends one |
| Worker | Deliver the file, with its own certificate, and only for a workload that the server has placed on it |
| Server | Check the numbers and fingerprints, store the records, and acknowledge them. A supervisor's chain has no signature, and [the server signs its own](../../../rfcs/0019-workload-trust-boundary/changes.md#other-architecture) |

## From a supervisor to the server

![The proxy gives the supervisor the content of the intent. The supervisor writes it and a checkpoint into its file, and then answers. Only now does the proxy connect. The supervisor sends the new records to the server, which answers with the latest number that it has stored. The outcome takes the same way later.](./path.d2)

1. **The proxy sends the content of the intent** to the supervisor through the supervisor-proxy pipe.
2. **The supervisor writes it to its file** with a number and the fingerprint of the record before. Then it waits until the line is on disk. The answer never depends on the network. Each write ends with a [checkpoint](integrity.md#checkpoints), a line with the latest number and fingerprint, and the time. Without new records, the supervisor writes a checkpoint once a minute.
3. **It answers the proxy, which only now connects.** At the end, the outcome takes the same way.
4. **Once a second, the supervisor sends what's new** over the [supervisor-server connection](../../../terms/supervisor-server-connection.md). It doesn't wait for a connection to close. After an interruption, it sends the records again.
5. **The server checks the numbers and fingerprints.** If they fit, it stores everything in one transaction. After the commit, it answers with the latest number that it has stored, with all before it, and the fingerprint. For records that it has already, it only answers again.
6. **Only that answer lets the supervisor delete records.**

**The file outlasts the workload's folder.** The worker keeps a folder of its own for the files of all workloads, and a `delete` leaves that alone. After the supervisor has ended, the worker sends what's left, and gets the answer.

**If a fire destroys a computer, nobody gets the records that it hasn't sent.** With a working connection, those are from about the last second. To avoid that, each connection would have to ask the server first. Then all traffic would stop whenever the server is away.

### Cost of a sync

On Linux, a sync to disk took 0.4 ms in one test and 6 ms in another, on different disks (the median of 300 each). Without it, opening a connection took [less than 2 ms](../workloads/network-policies.md#cedar). Connecting to a site on the internet often takes longer than both together. Connections that start together share one sync.

Nobody has measured the file on a Mac yet. An SQLite commit with one full sync [took 7 ms](https://github.com/tbhb-dev/afakt/pull/1532) on a busy one, so expect about that.

### A worker without a connection

These times count from when the supervisor loses its connection to the server, not when the worker loses its own. A connection that stops answering HTTP/2's `PING` counts as lost. If the connection works and only the server's answers are missing, nothing closes, and the records stay in the file, within its [limits](#limits).

| Time | What happens |
| --- | --- |
| At once | Running workloads go on. Records collect in the file. Each answer from the log [says](reading.md#coverage) until when it knows this workload. If only the supervisor loses its connection, [taking a credential back](../../../rfcs/0019-workload-trust-boundary/credentials.md#taking-a-credential-back) waits, but model requests work, and the worker still takes orders to stop. If the server is away, model requests, signatures, and new names [fail](../../../rfcs/0019-workload-trust-boundary/processes.md#end-of-a-process), and a person can't order a stop |
| After 5 minutes | The [rules expire](../workloads/network-policies.md#age-limit-of-the-rules). All external connections close, and new ones fail |
| After an hour | Only refusals still make records. With checkpoints and records of the usual size, that's about 7 MB an hour, and an empty file has room for about 9 hours |
| The connection is back | The supervisor or the worker sends everything in order. Each record has the writer's time, and the server adds its own |
| After 7 days (proposed), or once an operator removes the worker | The server writes an `audit.gap` for the chain, and calls the time since its last checkpoint `unknown` |
| The file comes back after that | The server takes it like any other, because its numbers and fingerprints still fit. The time becomes `known`, and a second `audit.gap` closes the first one |

## Limits

| Limit | Value (proposed) | Over it |
| --- | --- | --- |
| Connections of one workload in an hour | 10,000 | New ones wait, and an operator sees a warning |
| Records of [refusals](actions.md#refusals) | 100 a minute for each actor | An `audit.gap` with a count |
| Size of one record | 8 KiB | The writer refuses the action, and reports a fault. If it has happened already, an `audit.gap` |
| The supervisor's file | 60 MiB | New connections fail with `audit-unavailable` |
| Its reserve, for whatever ends | 4 MiB more, taken from the disk at the start | An `audit.gap` |
| Records that the server keeps in memory while its database is down | 10,000, all from Effect first | An `audit.gap` |

- **The largest record of a connection has about 6 KB.** It has a long path and a check for each claim. A record can't get much larger, because the guest's [information about a process](../workloads/process-identity.md#process-information) has a limit of its own.
- **Some lists don't fit into one record.** [`audit.expire`](storage.md#expiry), [`agent-tasks.delete`](actions.md#life-of-a-workload), and [`agent-conversations.delete`](actions.md#life-of-a-workload) (proposed) divide theirs into parts, and write them in one transaction. Then the limit doesn't stop the action.
- **The supervisor measures the file,** and doesn't rely on an average. In a [test](storage.md#growth), a connection with its lookup took 3.6 KB, so 10,000 of them need 36 MB. With the longest names and paths, a hostile guest fills the file sooner. Then only its own connections fail.
- **The worker counts the 64 MiB with the disk that a workload needs,** so it doesn't start one without the room. Other programs can still fill the disk. The reserve is there for that.
- **The server takes one batch from each supervisor, and then the next,** so a busy one doesn't delay the others.

## Gaps

**A gap is a record too.** When something happened without its record, the writer adds an `audit.gap` as soon as it can write again. It has the start, the end, the reason, and the number of missing records if the writer knows it. It never invents them. A new gap raises an alarm, because it's either a fault or somebody's work.

An action that failed with `audit-unavailable` isn't a gap, because it didn't happen. The server's log has it.

**After a crash, a writer can't know whether something is missing.** The server saves the time once a minute, also without new records. If its last end [wasn't clean](integrity.md#after-a-restore), the time from then to the start counts as `unknown`. For a supervisor, that's the time after its last checkpoint.

## When something fails

Each fault becomes a [fault page](/knowledge/engineering/faults/) together with the code that handles it. The names are proposals.

| Fault | What an operator sees | What still works | What to do |
| --- | --- | --- | --- |
| `audit-log-not-writable`: the server can't write to its database, or a sync fails | New work fails with `audit-unavailable`, and an alarm | `stop`, `kill`, `delete` for the virtual machine, the egress block, the quarantine, refusals. Running connections, and new ones for up to 5 minutes | Free some space, or start the database. Repeat only what failed with `not-saved` |
| `supervisor-audit-file-full`: the file is full, or the disk is | Its new connections fail, and an alarm | Open connections, stops, and their records in the reserve. If that's full too, a gap with a count follows later | Free the disk, or end the workload |
| `audit-receipts-missing`: the supervisor waits 5 minutes for the server's answer | The workload is `pending` in each answer | The workload, until its file is full | Look at the connection. If other workloads on the computer have none either, look at the computer |
| `audit-batch-refused`, when a number or fingerprint is wrong | An alarm with the workload and the first number that's wrong | The workload, until its file is full | Quarantine the workload, and keep the file. Somebody may have changed it |
| `audit-file-left-behind`: a supervisor has ended, and its file is still there | `pending`, with the worker's name | Everything | Start the worker, which then sends the file by itself |
| `audit-records-lost`: the worker doesn't come back | `pending`, and `unknown` after 7 days | Everything elsewhere | Bring back its disk, or remove the worker |
| `audit-log-changed`: `verify` finds a change | An alarm with the first wrong record | The log goes on | Compare it with the last export, and check the disk. If the disk is fine, treat it as a break-in |
| `audit-expiry-failed`: the daily expiry doesn't finish | A warning once the log is over its limit | Everything | Repair the database. The next day's run catches up |
| `claim-contradicted`: a workload's [claim](claims.md#a-wrong-claim) can't be true | An alarm with the record | The workload | Look at what else it did. Quarantine it if afakt has no bug there |

**A missing or wrong [mark at the start](integrity.md#after-a-restore) has no fault of its own.** The server writes an `audit.gap` with the reason, and that raises the alarm for missing records.

**No setting turns the refusal off.** If the server can't write the log, somebody has to repair that.

## Alarms

These are proposals, with the fields of an [alarm's record](../alarms/definitions.md#the-record). Each fault from the preceding table that has no row here only shows in the answers of the log.

| Alarm | Level | Faults | `after` | `agent-time` | `agent-tries` | `actions` | `ends-when` | `procedure` |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Somebody may have changed the audit log | Now | `audit-log-changed` | 0 | 0 | 1 | Save an export | An operator closes it | `changed-audit-log` |
| The server can't write its audit log | Today, for the operator at once | `audit-log-not-writable` | 1 minute | 0 | 0 | None | The fault ends | `free-disk-space` |
| A workload's audit records don't fit | Now | `audit-batch-refused` | 0 | 0 | 1 | Quarantine the workload, save an export | An operator closes it | `changed-audit-log` |
| A workload's audit file is full | Today | `supervisor-audit-file-full` | 5 minutes | 2 hours | 3 | Delete unused images | The fault ends | `free-disk-space` |
| A workload's audit records don't arrive | Today | `audit-receipts-missing`, `audit-file-left-behind` | 15 minutes | 4 hours | 3 | None | The fault ends | `missing-audit-records` |
| Audit records are missing | Today | `audit-records-lost`, and each new `audit.gap` without a fault of its own | 0 | 1 day | 1 | Save an export | Somebody has written down the reason | `missing-audit-records` |
| A workload's claim can't be true | Today | `claim-contradicted` | 0 | 2 hours | 1 | Quarantine the workload | Somebody has written down the reason | `contradicted-claim` |
| Old audit records stay | Today | `audit-expiry-failed` | 2 days | 1 day | 3 | None | The fault ends | `free-disk-space` |

- **The first one is `now`, because a guest may have taken over the server.** That's the case where [afakt couldn't contain a workload](../alarms/index.md#levels). A damaged disk looks the same at first.
- **No agent works on the second one.** The operator hears about the alarm at once, because no agent for it can start without a record. The server may still delete unused images by itself to free space, because [that doesn't need a record](actions.md#what-gets-in-and-what-doesnt).
- **The third one is `now` because something may have got out of the virtual machine.** The supervisor numbers and stores its records outside the guest, so a guest alone can't alter them. That's the case where [afakt couldn't contain a workload](../alarms/index.md#levels).
- **An agent that works on an alarm doesn't read the log.** It has the server save an export, which [only the operator can open](reading.md#who-may-read).

## Open questions

- **Which actions fail without a record, and what can wait?** Recommendation: whatever gives something fails. An end, a refusal, and an outcome go ahead, and their records wait in the reserve or in memory. Beyond that, afakt only counts them. The softest choice is to let connections go on without a record too. Then a full disk wouldn't stop a build, but a workload that fills the disk could hide where it sends data.
- **Does a connection wait for the disk?** Recommendation: yes, after a measurement on a Mac. The supervisor could also start the sync and the connection together, and hold back the guest's bytes until both have finished. That's more complex, and only makes sense if a sync takes more than 10 ms.
