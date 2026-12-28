---
type: Index
title: Change management
description: How agents, programs, and people alter what isn't a file in a repository, such as a deployment, a credential, or a DNS record. For people and agents who build afakt.
status: draft
updated: "2026-12-28"
tags: [afakt, change-management, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Change management

Running a product is work too. Somebody has to put a release into production, replace a credential, add a DNS record, or delete old data. That isn't code. In afakt, each of these is a **change**. Agents and programs make most of them.

These pages are a planned design, and nobody has built any of it yet. Everything here is a proposal, except for the [settled points](#settled-points).

## Pulls and changes

| The work | Record |
| --- | --- |
| Alters files in a repository, including docs and configuration | A [pull](../work-management/pulls.md) |
| Alters anything else | A [change](changes.md) |
| Alters nothing, such as research or a review | Neither. It leaves a report or a verdict |

The record covers the whole work, from the reason to the proof that it worked. Permission is one part of it, and most changes don't have to wait for any.

Its structure is like the one of a pull:

| A pull has | A change has |
| --- | --- |
| A head, which is the commit that it proposes | One version of its [steps](changes.md#steps) |
| Reviews of the head | Reviews of this version, unless the change is [routine](permission.md#routine-procedures) |
| Merges, each an attempt to bring the head in | [Attempts](changes.md#attempts) to carry out the steps |
| Checks before the merge | Checks after each step, because only the real target shows whether it worked |
| A revert, which is another pull | A way back for each step, which somebody reviews before the start |

## The model in one picture

![A change has one version of its steps at a time, and any number of attempts. Procedures can supply them. Reviews ask about the steps, and so does a question to the operator if the change is reserved for them. A program, an agent, or a person works on an attempt, which carries out the steps and alters targets. Holds keep new attempts away from a target. Each environment is one too. A change can lead to a deployment, which is one release in one environment. Work items and changes connect in any number, both ways. Merges and releases can start changes. Work items, pulls, releases, reviews, and questions have dashed lines, because other pages describe them.](./model.d2)

- **[Changes](changes.md)** has the record, its steps and attempts, and what happens when one fails.
- **[Environments](environments.md)** has what a change can alter, what runs where, and how two changes stay out of each other's way.
- **[Permission and access](permission.md)** says what may run without asking, and how an agent gets the access for it.

## An example

An API key for an outside service expires in three days, and a product in production uses it.

1. afakt sees the date and opens a change. It doesn't need a work item. The targets are the account at the service and the production environment.
2. An agent writes the steps. First comes a second key. The product gets it and restarts, and at the end, somebody deletes the old key. Each step but the last has a way back.
3. Another agent reviews the steps and finds a gap, because the nightly backup has the same key. The second version covers the backup too. It deletes the old key only after a day without any use of it. This version gets an approval.
4. Deleting the key is final. Because of that, the operator gets a question, with the steps, the verdict, and a recommendation. Their answer is yes.
5. Now the attempt starts. An agent requests one step after the other, and the server does it. No agent ever sees a key. After each step, a program runs the check.
6. The product and the backup work with the new key. From here on, production is free for other changes. The account has to wait for the last step.
7. A day later, the service says that nobody has used the old key since. The server deletes it, and the change is `done`.

If a check had failed before the last step, afakt would have put the old key back and deleted the new one. After the last step, it couldn't.

## What isn't a change

These are exceptions to the rule that whatever alters something outside a repository is a change. The operator has confirmed the one for releases, and the others are proposals.

- **A merge, or the publication or withdrawal of a release.** Each has [a record already](../release-management/index.md#the-end-of-a-release).
- **A program that keeps something the way that somebody decided.** Some restart a service or add copies under load. Others renew a sign-in, or put back what somebody edited by hand. The decision behind it had a pull or a change already.
- **The [recovery actions](../fdir/recovery.md) of the fault manager.** They bring back the normal way, with limits of their own. They also have to work while afakt can't store a change.
- **An action that the [definition of an alarm](../alarms/definitions.md) allows.** The definition had its review as a pull, and the history of the alarm shows each use. It can't allow anything [reserved](permission.md#who-decides).
- **[Containment](permission.md#access-for-one-attempt) during an incident.** The incident has the record. Bringing the thing back is a change.
- **What happens inside a workload, and edits to afakt's own records.** A workload goes away, and a record has its history.

Whatever else an agent or a person does to a target is a change, even a restart.

## Launches

`prepare` and `operate` are new kinds of work, and `review` gets another subject. The [other kinds](../work-management/launches.md#kinds-of-work) stay the same.

| Kind | Subject | Result |
| --- | --- | --- |
| `prepare` | A change without steps, or one with findings or a failed attempt | A version of its steps, or a reason to drop it |
| `operate` | An attempt with steps for an agent | What these steps did |
| `review` | A review of one version of the steps | Its verdict |

- **Of these, only `operate` alters a target.** `prepare` can read it, and that's all.
- **A step for a program doesn't need a launch.** A deployment often has only such steps.

## Around this design

[Incidents](../incident-management/index.md), [problems](../problem-management/index.md), and [releases](../release-management/index.md) have designs of their own. An incident can link to the change that caused it, and its responder restores the service through another one. A workaround for a problem is a change if it alters something. A release makes a version available, and a change puts it into an environment.

## afakt's own requirements

These drafts have the promises that matter most:

- [Steps that are up to the operator wait for a yes](../../../../../../requirements/server/work-service/reserved-change.yaml)
- [After a failure, an attempt goes back](../../../../../../requirements/server/work-service/failed-step-goes-back.yaml)
- [A target has one attempt at a time](../../../../../../requirements/server/work-service/one-attempt-per-target.yaml)
- [An agent gets only what its attempt allows](../../../../../../requirements/server/only-what-the-attempt-allows.yaml)
- [The operator can stop all work at once](../../../../../../requirements/server/stop-all-work.yaml)

## Settled points

- Changes are for work in which agents or programs do something other than writing code.
- Whatever somebody has to do that isn't an edit to code is a change, as long as it alters something.
- Publishing or withdrawing a release isn't a change, because the release is its record.

That a change has a record of its own is a proposal.

## Names

- **Change** always means this record. An edit to a file is part of a pull.
- **Steps** say what one change does. A [plan](../work-management/work-items.md#plan) says how to do a work item, and may contain changes.
- **Hold** keeps attempts away from a target. A [pause](../work-management/waiting.md#pauses) is for the work on a record, and a [restriction](../fdir/responses.md#restrictions) for a function of afakt.

## Later

- **Times for changes,** such as only at night, or never before a holiday.
- **One view of what's planned,** across all projects.
