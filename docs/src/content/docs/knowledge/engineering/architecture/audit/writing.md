---
type: Architecture
title: Record and effect
description: What comes first for each kind of action, the record or its effect, what happens when a record can't be written, and how records get from a worker's computer to the server.
x-afakt-id: 01manga4z1et4a7dcnem2b2j6w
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
sidebar: {label: Record and effect, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Record and effect

If actions can happen without a record, the log has holes. But if every action waits for one, a full disk could keep somebody from stopping an agent. This page says what waits, and what doesn't. It's for people and agents who build a part of afakt that acts. The whole page is a proposal.

## Three orders

**Giving waits for the record. Taking away never does.**

| Order | Steps | Without a record |
| --- | --- | --- |
| **Together** | The change and its record are one transaction in the database | The transaction fails, with both parts |
| **Record first** | The intent is on disk. Then comes the effect, and then the outcome | The action fails with `audit-unavailable`, before any effect |
| **Effect first** | The effect, and then its record | It has happened anyway. The record follows as soon as it can, or a [gap](#gaps) says that it's missing |

To find the order of a new action, ask these questions, and take the first yes:

1. Does it only end, refuse, or narrow something? **Effect first.**
2. Does it change nothing but the server's own database? **Together.**
3. Anything else, such as a connection, a command, a credential, or a look at private content? **Record first.** Nobody can take back what somebody has seen.

[Audited events](events.md#by-area) has the order of each event.

**Other systems choose differently.** In Kubernetes, a request fails because of a [failed audit event](https://kubernetes.io/docs/tasks/debug/debug-cluster/audit/) only in the mode `blocking-strict`, which isn't the default. Vault [refuses each request](https://developer.hashicorp.com/vault/docs/audit) that none of its audit devices can record. afakt does the same as Vault, except when something ends.

### Record first

- **Safe on disk means that the system has confirmed the write,** and not only taken it. After a power failure, the record is still there.
- **The outcome doesn't hold anything up.** The action has happened by then, even if the writer can't save that. The server adds `unknown` later.
- **afakt never repeats an effect because its outcome is missing.** A push to GitHub may have worked.

### Effect first

These never wait: every refusal, `stop`, `kill`, `pause`, `delete` for the virtual machine, a cancelled launch, an egress block, a quarantine, a sign-out, a revoked token or certificate, a port that closes, and the grants of a deleted secret.

- **The server first ends the thing in its own memory** and at the worker. Then it changes the database.
- **If the database is what's broken, the end isn't saved yet.** The server keeps it, tries again, and the command says so. Until it's saved, a restart of the server would forget it. The command fails with `not-saved`, so that nobody takes it for done.
- **Deleting data isn't the same as ending something.** `afakt workload delete` ends the virtual machine at once. Its disks go only after the record is there, because the [evidence](../workloads/containment.md#forensic-data) goes with them.
- **A new `forbid` rule has the order Together,** because rules are in the database. If that's down, an operator still has the egress block and the quarantine.

## Who writes

| Program | Writes | Where |
| --- | --- | --- |
| `afakt server` | Everything that it decides or does, and what workers report | Its database |
| `afakt-workload`, the supervisor | Name lookups, connections, violations, new rules, and the steps of a block or a quarantine | A file on its computer, then the server's database |
| Worker | Nothing, because it doesn't decide anything. It reports results, and the server writes them | |
| `afakt-workload-proxy` | Nothing. It reads the guest's data, so a guest could control it | |
| Guest, harness, `af` | Nothing | |
| `afakt` command, web UI | Nothing. The server records their requests | |

**A workload never writes a record,** and it can't stop one either. It can only cause thousands of them, and [limits](#limits) stop that.

## From a supervisor to the server

![The proxy sends the supervisor a name and a port. The supervisor checks the rules, and writes the intent into its file. After that, it connects. When the connection closes, it writes the outcome. Once a second, it signs the new records, and the proxy passes them to the server. The server checks the signature and the chain, and stores them. Its signed receipt comes back through the proxy. The supervisor checks the receipt and deletes the records from its file.](./path.d2)

1. **The supervisor writes the intent to its file,** and waits until it's on disk. This is the same for a worker beside the server and for one far away. The answer never depends on the network.
2. **It connects.** At the end, it writes the outcome.
3. **Once a second, it sends the new records** over the [supervisor connection](../workloads/network-egress.md#supervisor-connection), signed with the key of its certificate. The proxy opens the streams of that connection, and a guest could control the proxy. With the signature, the proxy can hold records back, but can't change or invent any.
4. **The server checks the signature and the workload,** and whether the records continue the [chain](integrity.md#the-chain). Then it stores them in one transaction. If they arrive twice, it ignores the second time.
5. **A signed receipt goes back.** It has the chain, and the last sequence number with its hash. The server signs its [rules](../workloads/network-policies.md#rules-for-a-running-workload) in the same way.
6. **Only a receipt lets the supervisor delete records.** An answer without a valid signature doesn't count.

**A message queue on the path lost.** afakt has one, NATS JetStream. It would be one more place where records could wait, and one more that could lose them. The supervisor would still have to wait for the database's receipt.

**Closing the last gap would need the server for each connection.** If a fire destroys a computer, nobody gets the records that it hasn't sent. While the connection works, those are from about the last second. Asking the server first would stop all traffic whenever it's away.

### Cost of a sync

On a Linux server with a solid-state drive, a sync to disk took 6 ms (the median of 300, with 8 ms as the longest). Without it, opening a connection took [less than 2 ms](../workloads/network-policies.md#cedar) in a test. Connecting to a site on the internet often takes longer than both together. Connections that start together share one sync. Nobody has measured a Mac yet, where a full sync is a call of its own.

### A worker without a connection

| Time | What happens |
| --- | --- |
| The connection breaks | Running workloads go on. Records collect in the file. Model requests and other internal names fail |
| Up to 5 minutes | New connections still work, by the last rules |
| After 5 minutes | The [rules expire](../workloads/network-policies.md#age-limit-of-the-rules). All external connections close, and new ones fail. The supervisor records that |
| The connection is back | The supervisor sends everything in order. Each record has both times, its own and the server's |
| The supervisor has ended meanwhile | The worker finds the file and sends it. The server notes that a worker delivered it, because the supervisor's key ended with it |
| The computer never comes back | The server ends the chain with an `audit.gap` that has the last sequence number it saw. Each open intent gets the outcome `unknown` |

The file only has to last for those 5 minutes. After that, nothing new needs a record.

**A worker deletes the folder of a workload only after the server has the whole chain.**

## Limits

| Limit | Value (proposed) | Over it |
| --- | --- | --- |
| Connections of one workload in an hour | 10,000 | New ones wait, and an operator sees a warning |
| [Refusals](events.md#refusals) with a record of their own | 100 different ones a minute for each actor | One record with a count |
| The supervisor's file | 64 MiB | New connections fail with `audit-unavailable` |
| Part of it for whatever ends | 1 MiB, taken from the disk at the start | An `audit.gap` |
| Records that the server keeps in memory while its database is down | 10,000, only from Effect first | An `audit.gap` |

- **The file is large enough.** At the highest rate that the guest connection allows, 64 connections a second, 5 minutes make 19,200 connections. With a lookup and an outcome each, that's 2.2 KB for each connection, and 43 MB in all.
- **One workload can't use up another one's room,** because each has a file of its own.
- **The server takes one batch from each supervisor, and then the next,** so a busy one doesn't delay the others.

## Gaps

**A gap is a record too.** When something happened without its record, the writer adds an `audit.gap` as soon as it can write again. It has the start, the end, the reason, and the number of missing records if the writer knows it. It never invents them.

The server also writes one when it starts after a crash, if records could be missing. A gap raises an alarm, because it's either a fault or somebody's work.

## When something fails

| Failure | What still works | What doesn't |
| --- | --- | --- |
| The server can't write to its database | Stops, refusals, quarantine. Running connections, and new ones for up to 5 minutes | Launches, commands, grants, changes, pushes |
| The disk of a worker's computer is full | Stops, and their records in the reserved part | New connections of its workloads |
| The server is down | The same as for a worker without a connection | |
| The server refuses records, because the chain doesn't fit | Running workloads, until the file is full or the rules expire. An operator gets an alarm | The supervisor can't delete anything |

**No setting turns the refusal off.** If the server can't write the log, somebody has to repair that.

## Open questions

- **Which actions fail without a record?** Recommendation: those with the orders Together and Record first, as above. The softest choice is to refuse only secrets, commands, and changes, and to let connections go on without a record. Then a full disk wouldn't stop a build, but a workload that fills the disk could hide where it sends data.
- **Does a connection wait for the disk?** Recommendation: yes, after a measurement on a Mac. The supervisor could also start the sync and the connection together, and hold back the guest's bytes until both have finished. That's more complex, and only makes sense if a sync takes more than 10 ms.
