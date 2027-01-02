---
type: Index
title: Audit log architecture
description: What afakt's audit log answers, what an audit record is, and which parts exist, for people and agents who build it.
status: draft
updated: "2026-12-31"
tags: [afakt, audit, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Audit log architecture

The audit log says who did what in afakt, on whose authority, and whether a rule allowed it. One person runs afakt here, on more than one computer, and its agents work alone. Nobody watches them while they do. Afterward, the log tells that person what happened.

**These pages describe the finished design, and nearly everything here is a proposal.** [Today](#today) says what's on `main`. [What's settled](#whats-settled) lists the points with a decision.

## The questions

Everything in this design has to help answer one of these. What helps with none of them stays out.

| Question | Example |
| --- | --- |
| Which agent did this, and who had it started? | A commit looks wrong. Which maker launch made the commit, which workload pushed it, and who created the task or conversation? |
| Which credential did it use? | A key leaked. Which launches had it since May? |
| Was it allowed, and which rule decided? | A connection failed. Which row of the rules refused it? |
| What left a workload, and for where? | A site turns out to be hostile. Which workloads connected to it, and how much did they send? |
| What changed a policy, a role, a setting, or afakt itself? | Agents can publish ports now. Since when, and who changed that? |
| Is anything missing or changed? | An agent may have tried to hide something. Would anybody notice? |

[Reading the log](reading.md#the-questions-as-commands) has a command for each of them.

## The whole in five minutes

![The workload's proxy gives the content of a record to the supervisor. That numbers it, writes it to a file, and then sends it to the server, which acknowledges it. The server stores all records in its database. To give something, the record comes first, and to end or refuse something, the effect does.](./overview.d2)

- **An audit record is one event in a public format,** the Open Cybersecurity Schema Framework (OCSF), as one line of JSON. It says who did what to which object, and what decided that. [The record](record.md) has the fields, and those that afakt adds.
- **Only two programs write records:** `afakt server` and the [supervisor](../workloads/supervision.md) of a workload. For what happens in a workload's network, the [proxy gives the content](../../../rfcs/0019-workload-trust-boundary/processes.md#records-and-logs), and the supervisor numbers, stores, and sends the record. Server, supervisor, and proxy all run outside the workload. What the guest says about itself is in a separate field, marked as a [claim](claims.md). The host can check some of these, and no check makes one a fact.
- **Whatever gives someone something waits for its record,** such as a secret, a command, or a connection. Without the record, afakt refuses. The grant of a credential has [one record](record.md#the-grant-of-a-credential), and each request that uses the credential points to it.
- **Whatever takes something away never waits.** A stop, a refusal, or a quarantine happens first, even with a full disk or a broken database, and its record follows once afakt can write again. [Record and effect](writing.md#one-rule-for-each-branch) has the rule.
- **Each answer says what it covers.** The records of a workload can arrive late, and an empty answer mustn't hide that. [Reading the log](reading.md#coverage) explains it.
- **A missing or damaged record shows.** Each record has the fingerprint of the one before, and the server checks them once a day. That doesn't stop somebody who controls the server. [Integrity](integrity.md) says against whom it helps.
- **The records are in the server's database.** What supervisors write stays for 90 days after the workload's end (proposed), such as connections and name lookups. Everything else stays for a year.

| Page | Answers |
| --- | --- |
| [The record](record.md) | Which fields it has, which of them come from OCSF, who the actor is, and what never gets in |
| [Claims](claims.md) | What the host can check of what a guest says, and what that shows |
| [Audited actions](actions.md) | The actions in each area, and the number of records on a normal day |
| [Record and effect](writing.md) | What comes first, what happens without a record, how records get to the server, and the faults and alarms |
| [Integrity](integrity.md) | How somebody notices a missing or changed record |
| [Storage](storage.md) | Tables, retention, growth, backup, and restore |
| [Reading the log](reading.md) | What an answer covers, commands, and export |
| [Adding an action](adding-an-action.md) | What a new part of afakt has to do, and the tests for it |

## Definition of an audit record

**An audit record says that somebody decided or did something that changes what others can do, know, or trust.** It needs an actor and a decision. If nobody asked and nobody decided, it's something else:

| Kind | Answers | Why it isn't the audit log |
| --- | --- | --- |
| [Logs, traces, and metrics](../observability/index.md) | What happened inside, and how long did it take? | They may lose data, and afakt keeps them for days. Anything in a workload can send them |
| [Fault report](../fdir/reports.md) | What's broken now? | It describes a condition. No one did it on purpose |
| History of a workflow in Temporal | Which step is it at? | It keeps a workflow going. Temporal [deletes it](https://docs.temporal.io/temporal-service/temporal-server#retention-period) some time after the workflow ends |
| History of a state, such as a launch's | When did it change from one state to the next? | It has every change, also those that nobody decided. The audit log has the request |
| Model requests and tool calls | What did one launch send to a model or a tool? | They have [tables of their own](actions.md#what-gets-in-and-what-doesnt), with one row each. Each row has the ID of the [grant](record.md#the-grant-of-a-credential) that it used |
| Session transcript | What did the agent say? | It's content. The audit log never has any |

The trace ID connects them. An audit record leads to the logs of the same request, as long as those exist.

## What's settled

- The records are events in [OCSF](record.md), with an extension for what it doesn't have.
- Each grant of a credential has one audit record. A model request points to the record of its grant.
- Each operation of the API states what it audits. That includes operations that only read. See tbhb-dev/afakt#308.
- An [audit record](../observability/index.md#kinds-of-records) never exists as telemetry only.
- afakt doesn't put secrets, prompts, or bodies into a record. Only a guest can, with a [name that it chooses](record.md#what-never-gets-in).

Everything else is a proposal.

## Requirements, faults, and alarms

- **Its [requirements](/knowledge/engineering/requirements/) and [constraints](/knowledge/engineering/constraints/) aren't approved yet.** Most are drafts. A requirement that depends on an [open decision](#open-decisions) is `wip`. The requirements have the tag `audit`. Each page of this design links to those that it explains.
- **It adds a [system](/knowledge/engineering/systems/), also as a draft:** the audit commands.
- **It doesn't add a [need](/knowledge/product/needs/).** The existing ones cover it, above all the need to see what's going on without asking an agent.
- **Its [faults](writing.md#when-something-fails) and [alarms](writing.md#alarms) are tables for now.** A fault page has to name the code that handles it, and that code doesn't exist yet.

## Open decisions

| Decision | Recommendation | What it changes |
| --- | --- | --- |
| [How long does afakt keep records?](storage.md#how-long-records-stay) | 90 days for the chains of supervisors, a year for everything else | 4.7 GB with 100 launches a day. A year for all is 13.8 GB. After its time, nobody can look a record up anymore |
| [Does another computer sign the state of the server's log?](integrity.md#what-lost) | Not now | Whoever controls the server can rewrite the log unnoticed. The threat model counts the server's computer and its accounts as trusted, so that leaves a guest that took the server over |
| [Which actions fail without a record, and what can wait?](writing.md#open-questions) | Whatever gives something fails. Ends, refusals, and outcomes go ahead. Their records wait, and over a limit afakt only counts them | A full disk stops new work, but never a stop |
| [Does a connection wait for the disk?](writing.md#cost-of-a-sync) | Yes, after a measurement on a Mac | 0.4 to 6 ms for each connection on Linux, and probably about 7 on a Mac |
| [Does each permitted connection have a record?](actions.md#open-questions) | Yes | Nearly nine of ten records are about the network |
| [Is the first lookup of a name enough?](actions.md#open-questions) | Yes | The log has the first time of each name in a launch, or while none runs. It doesn't say how often |
| [Which looks at private content have a record?](actions.md#what-gets-in-and-what-doesnt) | Files, transcripts, and output of commands | About 200 records a day. Without them, nobody knows who read a transcript |
| [Does an export always have the whole log?](reading.md#export) | Yes | About 0.2 GB after a year, and 3 GB unpacked. Nobody gets a proof for one evening only |
| [What does telemetry get?](#copies-of-the-log) | Only the number of records for each action and result | Dashboards can't show a site or a name. The log can |
| [Does afakt register a number for its extension of OCSF?](record.md#afakts-extension) | Not now, because no record needs one | Registering puts afakt's name on a public list. Without it, somebody who loads the extension beside others has to pick one for it |
| [Which claims does the host check by itself?](claims.md#open-questions) | Those that it can compare with its own records and with the files of an image. It never reads a workload's memory for that | A list of hashes for each image. Somebody who attacks a guest can still lie about what runs in it |

## Copies of the log

afakt doesn't put secrets into the log, but a guest can hide one in a [name that it chooses](record.md#what-never-gets-in). The log also shows who did what, and where a workload connects to. A copy needs the same care as the database:

| Place | Gets | Who can read it |
| --- | --- | --- |
| The server's database | Everything | The server's user, and through the commands the operator |
| A host | The records of its own workloads, until the server has them | The worker's user |
| Backups and exports | Everything from their time | Whoever has the file. afakt can't delete anything in it |
| Telemetry | The number of records for each action and result | Whoever can open the dashboards |

**Telemetry never gets a record, not even as a copy.** Its store can belong to somebody else, and people outside can often read dashboards. An alarm about the log takes the way of all [fault reports](../fdir/reports.md).

## Left for later

One operator doesn't need these yet. They can come later without a change to the record:

| Part | Until somebody needs |
| --- | --- |
| Reading by other people and by agents, with permissions | A second person, or an agent that answers alarms |
| A page in the web UI | To look around more often than the commands make comfortable |
| A stream of the records to another tool that reads OCSF | Such a tool. Until then, it can read an [export](reading.md#export) |
| A [copy of the disks](claims.md#a-copy-of-the-disks) to check a claim | A quarantine, which has to make the copy first |
| An API for other programs, and answers in pages | To read the log from another computer |
| Proof for a part of the log | To give somebody only that part |
| A comparison of the log with the rest of the database | To find a part of afakt that forgets its record, beyond what the [tests](adding-an-action.md#tests) find |
| [Checkpoints of the server's chain](integrity.md#what-lost) on another computer | To convince somebody who doesn't trust the operator |

## Today

- **There's one table, `audit_events` in the new server, `afakt-server-next`,** and `secret_audit_events` in today's server.
- **`created` is an attempt.** `internal/app/secrets` writes it before it stores the value and the secret's record. After a crash halfway, the next start uses the entry to find the value and delete it.
- **`granted` is a load.** The code in `internal/app/llmprofiles` asks for it when it loads the secret of an LLM profile into memory, with the purpose `profile-load`. Later requests use the value from memory. The renewal of an `agy` sign-in loads it with the same purpose, and each download of afakt's private image has an entry with the purpose `image-pull`. A third purpose, `model-requests`, has code, and nothing calls it.
- **Model requests don't have the grant's ID yet.** `Resolve` in the same package returns the secret and its version, and drops the ID. The decision for that link exists, and nobody has built it.
- **The entry comes first.** If the server can't write it, the action fails with `audit-unavailable`.
- **The table only grows.** Triggers in both databases refuse to change or delete an entry.
- **Nobody can read it yet,** except with a database tool. The code has a function for it that no command or route uses.
- **The entries have no link to each other.** Somebody who can write to the database file can remove one, and nobody would know.
- **The new server also records what happens to workers and their identities:** `worker-tokens.create`, `worker-tokens.delete`, `workers.join`, `workers.remove`, `certificates.issue` for each use of a worker's lasting key, `certificates.check` for a certificate that it didn't issue, and `workload-tokens.reissue` for each token that a worker gets for a supervisor. A refused proof at the join or at a renewal has a record too, and repeats within a minute count together.
- **No other part of afakt writes an audit entry.** The pages on workloads, network, and commands describe theirs as plans.

The [tables in this design](storage.md#tables) replace both, without the old entries of `secret_audit_events`.
