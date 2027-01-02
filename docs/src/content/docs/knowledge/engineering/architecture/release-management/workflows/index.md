---
type: Index
title: Workflows of release management
description: How Temporal workflows take a release from its first commit check to every destination, or out of them again. Covers who starts which workflow.
status: draft
updated: "2026-12-29"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of release management

The [release model](../index.md) says which records there are. These pages say what moves them. For that, afakt has two workflows in Temporal. None of it has code yet, and everything on these pages is a proposal.

| Workflow | One run takes care of | It ends when |
| --- | --- | --- |
| [Release](release/index.md) | One release, from its commits to its last channel, or its withdrawal | The release counts as [settled](#settled-releases) |
| [Publication](publication/index.md) | One release at one destination | The destination has what the release says, or never gets it |

**Each destination has a workflow of its own,** because destinations don't wait for each other. A store may need days for its review, and the registry next to it takes a minute.

They fit every [model of release](../index.md#models-of-release). What differs between a library, an app, and a service is in the settings of the product, and the workflows read those before each move.

These pages have the rest:

- [Common rules](common-rules.md)
- [Gaps in the model](gaps.md)

## Who starts what

![A merge, a schedule, a person, or an agent leads to a release, which the work service opens. The work service then starts the release workflow. That one has the build system make the artifacts. It starts a review if a channel requires one, and a publication workflow for each destination. Only the publication workflow writes to a destination. If one of the two asks something or writes a work item, the work service starts the workflow for that. Dashed lines mark everything that these pages don't describe.](./starts.d2)

Each kind of start has one starter, as in [work management](../../work-management/workflows/index.md#who-starts-what):

| Start | Only starter | When |
| --- | --- | --- |
| Release workflow | The work service | A release isn't [settled](#settled-releases) |
| Publication workflow | The release workflow | A destination lacks something that the release says, or still has a withdrawn one |
| Build of a release | The release workflow, at the build system | The commits have passed their checks and reviews |
| Work of the kind `notes` | The release workflow | [An agent has to write them](release/build-and-notes.md#notes) |
| Review of a release | The release workflow | A channel requires a verdict |
| Question workflow | The work service, as for every question | A channel needs a yes, or a workflow can't go on |
| Work item workflow | The work service, as for every item | One of these workflows has [written an item](#work-items-from-these-workflows) |

**These starts belong to others:**

- **A deployment.** The server compares each environment with the channel that it follows, and [opens a change](../../change-management/environments.md#environments) if they differ. That's also true after a withdrawal. The release workflow neither writes that change nor waits for it.
- **A change around a release,** such as the account at a new destination, new credentials, or a repair of afakt's own records. Whoever needs one writes it, and the workflow of [change management](../../change-management/index.md) does the rest.
- **The verification of a criterion** about a release. The [work item workflow](../../work-management/workflows/work-item/index.md) starts it, and gets a wake when a release with one of its pulls is out.

### Who opens a release

Only the work service opens a release, and writes the record and the version in one transaction. If the [release workflow](release/build-and-notes.md#a-failed-build) drops one and the next has to follow, it calls the same function. That happens at the times in the [setting of the product](../releases.md#start). A person can request a release, and so can an agent whose kind of work [has the right](../../work-management/agents.md#rights-of-each-kind).

- **Only one release of a line is without artifacts at a time.** The next one can open once this one has its artifacts or is `dropped`. Whatever has merged by then goes into it. That's how two or more pulls get into one release.
- **A request for something that a release already contains** returns that release, and opens nothing.
- **A pause of the product's releases** holds new ones back too. The request stays, and counts after the pause.
- **A request doesn't permit anything.** Each release has to meet [the same conditions](publication/conditions.md#conditions-for-the-start), whoever asked for it.

Once the build is over, that same setting says when the next release opens:

| Start | The next release opens |
| --- | --- |
| `merge` | At once, if a merge has changed one of the product's artifacts, and no release contains it yet |
| `schedule` | At the next set time, if there's something new. If a set time has passed during the build, it opens at once |
| `request` | Only if somebody has requested one. Another merge isn't enough |

With each setting, a request that arrives during the build counts as soon as the build is over.

**A replacement isn't a new start.** If the [commits need a repair](release/build-and-notes.md#proof-for-the-commits) or the [version is wrong](release/build-and-notes.md#a-wrong-version), the next release takes over the merge, the set time, or the request that the old one came from. With `request`, somebody has asked for that release already.

### Work items from these workflows

In three cases, a program writes a work item, and nobody else does. Each case has one activity for it:

| After | Activity | Item |
| --- | --- | --- |
| The [second failed build](release/build-and-notes.md#a-failed-build) | `DropRelease` | A `Defect` for the line, or the release as one more case in the open one |
| A [refusal](publication/attempts.md#after-a-refusal) by a destination | `OpenItem` | A work item with the reasons of the destination |
| A [withdrawal](release/channels.md#a-withdrawal) | `OpenDefects` | A `Defect` for each product with the bad code |

**Each of these items waits for the operator's yes,** after another agent has approved it. Completing the text and reviewing it [don't need that yes](../../work-management/workflows/common-rules.md#before-each-launch). These workflows are a new kind of automation, and [the rights of each origin](../../work-management/origins.md#rights-of-each-origin) have no row for them. Should they get one? That's an [open question](#open-questions). A withdrawal goes ahead without that yes, because only the repair has to wait.

### Settled releases

A release counts as settled when nothing more has to happen for it. afakt works that out from the records, and doesn't store it:

| State of the release | It counts as settled |
| --- | --- |
| `open` | Never |
| `released` | Once it's in each channel that still takes it, at each destination there. After an undone withdrawal, that includes [taking off the mark](publication/attempts.md#the-writes-of-an-attempt) |
| `withdrawn` | Once no destination offers it any more, unless the operator has left it there. Each product with the bad code has its `Defect`, even if that still waits for a yes |
| `dropped` | Always |

**A closed channel doesn't take the release any more.** That's the case if a newer one [has taken its place](release/channels.md#newer-releases) there, or if the operator has said no. A [wrong version](release/build-and-notes.md#a-wrong-version) closes every channel that the release isn't in yet. A refusal or the operator's answer can do the same for one destination. If the operator later says yes, the channel is open again.

**A settled release can become unsettled.** Somebody withdraws it years later, for example. The next wake then starts a new run of its workflow. That also happens if the product gets another channel, and this is still its newest release.

## Not on these pages

- **How a release gets into an environment,** in which order environments follow, how long afakt watches a new deployment, and when it goes back. That's part of [change management](../../change-management/environments.md), and [RFC 0007](../../../../rfcs/0007-deployments/index.md) proposes that it stays there.
- **How the build system works.** For these workflows, it takes commits and returns artifacts with their evidence. Where checks and builds run is an open decision.
- **The merge.** That's the last step of the [pull workflow](../../work-management/workflows/pull/index.md).
- **Renewals at a destination,** such as a signed list that [expires](../publishing.md#destinations). A schedule does that, and no release changes.

## Open questions

1. **Does a pause hold back a write in the middle of an attempt?** The proposal is yes. The price is that a destination may have the files of a release for a while, without a channel that points to them.
2. **Does a stop also hold back the withdrawals that agents asked for?** The proposal is yes, as [the requirement](../../../../../../../requirements/server/stop-all-work.yaml) says. The operator sees them in the answer to the stop, and can ask for each one.
3. **Do the [items from these workflows](#work-items-from-these-workflows) need the operator's yes?** For now, they do.
   - **For an exemption:** builds can go on failing until the yes, and the work only restores what the product did before.
   - **Against it:** a refusal can lead to work on something new, which nobody has agreed to.
