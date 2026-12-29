---
type: Index
title: Workflows of release management
description: How Temporal workflows take a release from its first commit check to every destination, or out of them again. Covers who opens a release, who starts which workflow, pauses and stops, and what the model still lacks.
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
| [Release](release.md) | One release, from its commits to its last channel, or its withdrawal | The release counts as [settled](#settled-releases) |
| [Publication](publication.md) | One release at one destination | The destination has what the release says, or never gets it |

**Each destination has a workflow of its own,** because destinations don't wait for each other. A store may need days for its review, and the registry next to it takes a minute.

They fit every [model of release](../index.md#models-of-release). What differs between a library, an app, and a service is in the settings of the product, and the workflows read those before each move.

## Who starts what

![A merge, a schedule, a person, or an agent leads to a release, which the work service opens. The work service then starts the release workflow. That one has the build system make the artifacts. It starts a review if a channel requires one, and a publication workflow for each destination. Only the publication workflow writes to a destination. If one of the two asks something or writes a work item, the work service starts the workflow for that. Dashed lines mark everything that these pages don't describe.](./starts.d2)

Each kind of start has one starter, as in [work management](../../work-management/workflows/index.md#who-starts-what):

| Start | Only starter | When |
| --- | --- | --- |
| Release workflow | The work service | A release isn't [settled](#settled-releases) |
| Publication workflow | The release workflow | A destination lacks something that the release says, or still has a withdrawn one |
| Build of a release | The release workflow, at the build system | The commits have passed their checks and reviews |
| Work of the kind `notes` | The release workflow | [An agent has to write them](release.md#notes) |
| Review of a release | The release workflow | A channel requires a verdict |
| Question workflow | The work service, as for every question | A channel needs a yes, or a workflow can't go on |
| Work item workflow | The work service, as for every item | One of these workflows has [written an item](#work-items-from-these-workflows) |

**These starts belong to others:**

- **A deployment.** The server compares each environment with the channel that it follows, and [opens a change](../../change-management/environments.md#environments) if they differ. That's also true after a withdrawal. The release workflow neither writes that change nor waits for it.
- **A change around a release,** such as the account at a new destination, new credentials, or a repair of afakt's own records. Whoever needs one writes it, and the workflow of [change management](../../change-management/index.md) does the rest.
- **The verification of a criterion** about a release. The [work item workflow](../../work-management/workflows/work-item.md) starts it, and gets a wake when a release with one of its pulls is out.

### Who opens a release

Only the work service opens a release, and writes the record and the version in one transaction. If the [release workflow](release.md#a-failed-build) drops one and the next has to follow, it calls the same function. That happens at the times in the [setting of the product](../releases.md#start). A person can request a release, and so can an agent whose kind of work [has the right](../../work-management/agents.md#rights-of-each-kind).

- **Only one release of a line is without artifacts at a time.** The next one can open once this one has its artifacts or is `dropped`. Whatever has merged by then goes into it. That's how two or more pulls get into one release.
- **A request for something that a release already contains** returns that release, and opens nothing.
- **A pause of the product's releases** holds new ones back too. The request stays, and counts after the pause.
- **A request doesn't permit anything.** Each release has to meet [the same conditions](publication.md#conditions-for-the-start), whoever asked for it.

Once the build is over, that same setting says when the next release opens:

| Start | The next release opens |
| --- | --- |
| `merge` | At once, if something has merged that no release contains yet |
| `schedule` | At the next set time, if there's something new. If a set time has passed during the build, it opens at once |
| `request` | Only if somebody has requested one. Another merge isn't enough |

With each setting, a request that arrives during the build counts as soon as the build is over.

**A replacement isn't a new start.** If the [commits need a repair](release.md#proof-for-the-commits) or the [version is wrong](release.md#a-wrong-version), the next release takes over the merge, the set time, or the request that the old one came from. With `request`, somebody has asked for that release already.

### Work items from these workflows

In three cases, a program writes a work item, and nobody else does. Each case has one activity for it:

| After | Activity | Item |
| --- | --- | --- |
| The [second failed build](release.md#a-failed-build) | `DropRelease` | A `defect` for the line, or the release as one more case in the open one |
| A [refusal](publication.md#after-a-refusal) by a destination | `OpenItem` | A work item with the reasons of the destination |
| A [withdrawal](release.md#a-withdrawal) | `OpenDefects` | A `defect` for each product with the bad code |

**Each of these items waits for the operator's yes,** after another agent has approved it. Completing the text and reviewing it [don't need that yes](../../work-management/workflows/index.md#before-each-launch). These workflows are a new kind of automation, and [the rights of each origin](../../work-management/origins.md#rights-of-each-origin) have no row for them. Should they get one? That's an [open question](#open-questions). A withdrawal goes ahead without that yes, because only the repair has to wait.

### Settled releases

A release counts as settled when nothing more has to happen for it. afakt works that out from the records, and doesn't store it:

| State of the release | It counts as settled |
| --- | --- |
| `open` | Never |
| `released` | Once it's in each channel that still takes it, at each destination there |
| `withdrawn` | Once no destination offers it any more, unless the operator has left it there. Each product with the bad code has its `defect`, even if that still waits for a yes |
| `dropped` | Always |

**A closed channel doesn't take the release any more.** That's the case if a newer one [has taken its place](release.md#newer-releases) there, or if the operator has said no. A [wrong version](release.md#a-wrong-version) closes every channel that the release isn't in yet. A refusal or the operator's answer can do the same for one destination. If the operator later says yes, the channel is open again.

**A settled release can become unsettled.** Somebody withdraws it years later, for example. The next wake then starts a new run of its workflow. That also happens if the product gets another channel, and this is still its newest release.

## How they work

The [rules of work management](../../work-management/workflows/index.md#how-they-work) apply here too. The records decide, the only signal is `wake`, and the look at everything open sends it as well. For releases, that look goes through all that aren't settled. The workflows run on the Temporal worker in the server.

What's new:

- **The release says what should be, and the publication says what's there.** The publication workflow compares the two, and makes one [attempt](../publishing.md#attempts) after the other until they agree. A withdrawal takes the same way as a release, with another goal.
- **A wake starts a missing release workflow, but not a missing publication workflow.** The release workflow gets that wake too, and starts its child again with the same ID.
- **The publication is a child of the release workflow,** and so is a review. If the release workflow fails, both go on.
- **No state outside the records.** A release can wait for days, and the server gets updates in that time. Everything that a new run needs is in the database, or at the destination.

## Agents

Only one kind of work needs an agent that these workflows start themselves. The review workflow chooses its own.

| Work | Subject | Agent |
| --- | --- | --- |
| `notes` | The release | First a new one, and then whichever wrote the last version |
| `review` | The review | [For each review a new one](../../work-management/workflows/review.md#who-may-review), and never one that wrote the notes |

- **A workflow never creates a launch.** It calls `CreateAgent`, writes the agent's ID to the release, and then calls `Wait`, as [work management](../../work-management/workflows/index.md#agents-and-their-launches) does.
- **In the first build, an agent has one launch,** and its answer is the result. That's enough for both kinds. Until `Send` exists, each `notes` gets a new agent. That one finds the last version and all findings in the records.
- **[`MayStart`](../../work-management/workflows/index.md#before-each-launch) comes before each launch,** and also before a review and a build.
- **No agent builds, signs, publishes, or withdraws anything itself.** It can only request a release or a withdrawal. Programs do the work, and no agent gets a credential for it.

## Pauses, stops, and cancellation

| What happens | Release workflow | Publication workflow |
| --- | --- | --- |
| Somebody pauses the releases of the product | It doesn't start a build, an agent, or a review. What runs already can finish, and its result counts after the pause | It begins [no further write](publication.md#before-each-write) for a release. A [withdrawal](publication.md#conditions-for-a-withdrawal) goes on, and a new one can start. A write that's under way finishes |
| The operator stops everything, or safe mode begins | The same. In the first case, its agents end too | It begins no further write, not even for a withdrawal. The only exception is a withdrawal that the operator asks for after that. A write that's under way finishes |
| Somebody stops the agent for `notes` or the reviewer | The releases of the product get a pause, in the name of whoever did that (proposed) | The same as in every pause of the product |
| Somebody drops the release | The work service refuses that if [a destination could have it](release.md#drop-or-withdraw). Otherwise, the workflow cancels what runs, such as its build. Once that has stopped, it ends | It finds the release `dropped`, and ends as `skipped` |
| Somebody withdraws the release | It goes to `withdrawing` | It begins no other write for the release, and then [takes it out](publication.md#withdrawals) |
| Somebody cancels the workflow itself | It passes that on to its agent and its review. Its publications go on, and the next wake starts it again | It finishes the write that's under way, stores the result, and ends. The next wake starts it again |
| The workflow fails | The next wake starts it again. It finds its state in the records | The release workflow starts it again, and it [looks at the destination](publication.md#after-a-failure-of-the-workflow) before anything else |

**A pause also works between two writes of a publication.** The attempt of a change goes on instead, because a stop in the middle could break its target. Here, that can't happen. A channel moves last, so people never find a release there with only some of its files. And whoever pauses the releases expects that nothing else goes out.

**A store could otherwise publish in the middle of a stop,** because its review takes days and ends on its own. For that reason, afakt keeps the [last step at a store](publication.md#stores) for itself.

## Time limits

The [limits of work management](../../work-management/workflows/index.md#time-limits) also apply here. These are new, and first guesses:

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| A call to a destination or the build system | 30 seconds | 10 minutes |
| Sending the artifacts to one destination | 30 minutes, with a heartbeat | 1 hour |
| An activity that only waits, for example for an agent | 5 minutes, with a heartbeat every 30 seconds | No limit on its tries. The launch that it waits for has one |

After the last try at a destination, the workflow looks at what's there. If the write hasn't arrived, the attempt has `failed`, and [another one](publication.md#after-a-failed-attempt) follows later.

## Gaps in the model

The workflows need more than the [release model](../index.md) has today. Each is a proposal, with its reason on the page.

| Gap | Proposal |
| --- | --- |
| When does a newer release [take the place](release.md#newer-releases) of an older one? | Once it meets the conditions of that channel itself. Suppose that existing were enough. A product with a release every hour would then never get one into a channel that needs a day |
| Can somebody drop a release after its [first attempt](release.md#drop-or-withdraw)? | Only once each destination has shown that nothing is there. Until then, there's only a withdrawal, even for a release that's still `open` |
| What does a [yes](publication.md#how-long-a-permission-counts) cover? | The version, the digest of each artifact, the notes, the channel, and its destinations. The question has each of them in its subject |
| What does a release do if its [commits need a repair](release.md#proof-for-the-commits)? | afakt drops it once the repair has merged. The next one opens in the same transaction, and [replaces it](#who-opens-a-release) |
| How does afakt correct a [wrong `semantic` version](release.md#a-wrong-version)? | The pull gets a corrected answer to whether it breaks or adds something. afakt drops the release, or closes its other channels, and the next one counts from there |
| How does an attempt end that [a pause has interrupted](publication.md#before-each-write)? | As `failed`, with the pause as its cause. That doesn't count as a failure |
| Who may [undo a withdrawal](release.md#an-undone-withdrawal)? | The operator, or a change with its review. The release is `released` again, and needs each verdict and yes anew |
| What covers a pause of a release? | The one of its product. A release has none of its own |
| Where does the next launch find the agent that wrote the notes? | The release has a field for it, as an item has for its plan |

### Gaps in other areas

| Gap | Proposal |
| --- | --- |
| Who gets a pull judged that [merged without its verdict](release.md#proof-for-the-commits)? | The [pull workflow](../../work-management/workflows/pull.md), because it's the only starter of reviews for a head. It opens that review before it ends, and a finding that blocks becomes a `defect` |
| What does the [reviewer of a release](../../work-management/workflows/review.md#inputs-for-the-reviewer) get? | The version and the one before it, the notes, the pulls with their work items, and for a library, the comparison of its interface |
| How does the release workflow learn that a check passed in an environment? | The work service sends a wake to each release that waits for it, as for any other [wait](../../work-management/waiting.md) |
| Which kinds of wait are missing? | The review by a store, with a limit of 7 days, and the turn at a destination, with 1 hour |
| Which [function](../../fdir/responses.md#restrictions) does the permit for a write belong to? | A new one, `publish`. It needs the records and the credentials. A withdrawal has its own, `withdraw`, so a restriction on publishing [doesn't hold it back](publication.md#conditions-for-a-withdrawal) |

## Not on these pages

- **How a release gets into an environment,** in which order environments follow, how long afakt watches a new deployment, and when it goes back. That's part of [change management](../../change-management/environments.md), and [RFC 0007](../../../../rfcs/0007-deployments/index.md) proposes that it stays there.
- **How the build system works.** For these workflows, it takes commits and returns artifacts with their evidence. Where checks and builds run is an open decision.
- **The merge.** That's the last step of the [pull workflow](../../work-management/workflows/pull.md).
- **Renewals at a destination,** such as a signed list that [expires](../publishing.md#destinations). A schedule does that, and no release changes.

## Open questions

1. **Does a pause hold back a write in the middle of an attempt?** The proposal is yes. The price is that a destination may have the files of a release for a while, without a channel that points to them.
2. **Does a stop also hold back the withdrawals that agents asked for?** The proposal is yes, as [the requirement](../../../../../../../requirements/server/stop-all-work.yaml) says. The operator sees them in the answer to the stop, and can ask for each one.
3. **Do the [items from these workflows](#work-items-from-these-workflows) need the operator's yes?** For now, they do.
   - **For an exemption:** builds can go on failing until the yes, and the work only restores what the product did before.
   - **Against it:** a refusal can lead to work on something new, which nobody has agreed to.
