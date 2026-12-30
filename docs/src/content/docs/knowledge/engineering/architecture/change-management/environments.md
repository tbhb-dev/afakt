---
type: Architecture
title: Environments, deployments, and targets
description: What a change can alter, and what runs where. Covers targets, environments, deployments, configuration files, and how changes stay out of each other's way.
x-afakt-id: 01mayqehy6fg7sf4k7xjb5e5zq
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:50:00Z"
tags: [afakt, change-management, deployments, architecture]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Environments, deployments, and targets

A **target** is anything outside a repository that a [change](changes.md) can alter. If products run there, the target is an **environment**, and has a **deployment** for each release.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Targets

| Part | Meaning | Number |
| --- | --- | --- |
| Name | What people call it | 1 |
| Kind | `environment`, `account`, `computer`, `dns-zone`, or `data` | 1 |
| [Integration](../project-management/integrations.md) | How afakt reaches and reads it | 0 or 1. Without one, only a person can alter it |
| Address | What the integration calls it | 1 |
| Uses | Other targets that it depends on, such as the computer below an environment | Any |

Nobody has to fill in an inventory first. afakt adds a target when a change names it, and from then on, the target shows everything that has happened to it.

## Environments

An environment is a place where a product runs, and where the project picks the release. In the API, it's a target like any other. If other people pick it, there's no environment, because afakt neither reaches nor sees their computers.

Besides the parts of every target, it has these:

| Part | Meaning | Number |
| --- | --- | --- |
| [Products](../project-management/products.md) | What runs there | 1 or more |
| Follows | For each product, the [channel](../release-management/publishing.md#channels) and the [line](../release-management/releases.md#lines) whose newest release belongs here. Without one, somebody picks each release | 0 or 1 for each |
| Disposable | Nobody depends on it, and afakt can make it again. A preview of a pull is an example | Yes or no |
| Checks | What shows that the products work there, such as a request to an address. afakt runs them all the time, and not only after a deployment | 1 or more, or none if it's disposable |

**If the newest release there neither runs in the environment nor has a change that brings it there, afakt opens one.** That's the case after a new release, and also after a withdrawal. afakt waits if that release counts as failed, or if somebody went back from it in this environment. Whoever decides what an environment follows has decided that for every later release too.

**The order between environments belongs to the channel.** It can accept only releases that have worked in the test environment, for example. Production follows that channel, and doesn't have to know about the test environment.

**An environment shows why a product isn't up to date there.** Beside the release that runs, it has the newest one that belongs there. If they differ, it lists the reasons, each with its start and whoever can end it:

| Reason | Shown with it |
| --- | --- |
| A [hold](#holds) | Its author, and what ends it |
| The change waits | [What it waits for](../work-management/waiting.md), such as a verdict, an answer, or another attempt |
| The release has failed here, or somebody went back from it | The deployment and its reason. There's no change, so only the environment shows this |
| The release isn't in the channel yet | The condition that it doesn't meet |

## Deployments

A change is what somebody does, and a deployment is what's there afterward.

| Part | Meaning | Number |
| --- | --- | --- |
| Release | The version of the product | 1 |
| Environment | Where it runs | 1 |
| Change | What brought it there | 1 |
| State | One of the next four | 1 |

| State | Meaning |
| --- | --- |
| `starting` | An attempt is bringing it in. The one before it can still be `running` |
| `running` | Its checks passed. In one environment, that's true for at most one deployment of a product |
| `failed` | A check failed. The one before it stays, or comes back |
| `ended` | Another one took its place, or somebody removed the product |

**A `running` deployment can break later.** If a check of the environment fails three times in a row (proposed), that opens an [incident](../incident-management/incidents.md). While an attempt runs there, it goes back first, and the incident opens if the check still fails afterward.

Later, going back to an earlier release makes another deployment, with a change of its own.

## Fit for different products

| Product | Environments | Who carries out a deployment |
| --- | --- | --- |
| A hosted service | A test environment and production | A program, such as Argo CD |
| An app on the operator's own computer | That computer, if afakt manages it | The updater of the app. afakt [records it afterward](changes.md#changes-from-outside) |
| A service with a copy for each customer | One for each customer, and most follow the same channel | A program, with one change for each copy |
| A library, or an app that strangers install | None | Nobody, because its users pick the version |

A library can still have changes. When the credential for its package registry expires, the target is the account there.

## A release that fails

1. The merge of a pull leads to a release. The test environment follows a channel with every release, so afakt opens a change. It's [routine](permission.md#routine-procedures), and starts at once.
2. Argo CD brings the release in, and the check passes. This deployment is `running`, and the one before it has `ended`.
3. Because it worked there, the release also gets into the channel that production follows. That starts a second change.
4. In production, one request in twenty fails. The attempt puts the earlier release back, whose checks pass. The new deployment is `failed`, and the attempt is `undone`.
5. An agent for `prepare` reads the results. Another try would fail too, so it writes a `Defect` and drops the change. The next release has the fix, and gets a change of its own.

**A failed release doesn't go anywhere else.** If other environments wait for it, such as those of other customers, their changes don't start. Environments that follow the same channel get a release one after the other. A bad one stops at the first.

## Configuration files

Often, files in a repository say how an environment should look, and a program such as Argo CD applies them.

- **The pull is the decision, and the change is its effect.** After the merge, the integration opens a change. Its only step is to apply that commit.
- **Nobody has to look twice.** The verdict on the head counts for the change too. For that, the reviewer has to see the effect and not only the lines. A check on the head lists what the program would add, replace, and delete.
- **A question to the operator comes before the merge,** because the program doesn't wait for one afterward.
- **The merge waits for its turn at the target,** like the start of an attempt. Otherwise, the program would apply the files while something else is under way there. A pull that's a step or a way back of the attempt at that target doesn't wait.
- **For a new release, the change comes first.** One of its steps is a pull that edits the version. It needs a verdict, like any other pull.
- **A hold on the target also keeps new pulls from merging.** A pull can still merge if it's for an incident and afakt [has saved the logs](../incident-management/workflows/incident/steps.md#evidence-before-a-step), or if it's a step of a running attempt or of its way back.
- **The way back doesn't wait for a pull.** The program stops applying the files, and the earlier state comes back at once. A pull with its verdict then corrects the files, and the attempt isn't over before that.

## Changes to the same target

- **One attempt at a time.** It takes all its targets at the start, or waits. After its last step at a target has passed its check, that target is free again. If the attempt has to go back later, it waits until no other one runs there. Then it's next, ahead of any change that wants to start. Only one for an incident comes before it. It reads the target again first. After the way back there, the target is free again. When the way back no longer fits, the attempt is `halfway`.
- **Right before the start, afakt reads the targets again.** If they no longer look as they did for the reviewer, the steps need a new version.
- **The oldest change goes first,** among those that only wait for their targets. One for an incident comes before it, and so does one that's `halfway`.
- **A newer release replaces an older one that still waits,** but only once the newer one could start itself. If each new one had to wait for a review, and replaced the last one right away, none would ever arrive. afakt drops the change of the older one, or of a withdrawn release. Going back to an earlier one isn't affected.

## Holds

A **hold** keeps new attempts away from a target. It has a reason, an author, and a condition for its end.

| Reason | Holds back | Ends |
| --- | --- | --- |
| An [incident](../incident-management/incidents.md) | Changes to the environments that it affects. Its own wait only until afakt [has saved the logs](../incident-management/workflows/incident/steps.md#evidence-before-a-step) | When the product works again |
| A failed release | The changes that would bring it into other environments | When somebody finds that the release wasn't the cause. A newer release has its own change, and doesn't end the hold |
| The [budget](../service-levels/budgets.md#hold-on-deployments) of an objective has run out | Deployments of that product to that environment, except the ones for an incident or a problem | After 24 hours, or [before that](../service-levels/budgets.md#hold-on-deployments) if somebody solves the problems behind it |
| A defect needs a repair first | One environment | With the first release that contains the repair |
| The operator says so | What they choose, up to the whole project | Only when they say so |
| [Safe mode](../fdir/responses.md#safe-mode) | Everything | With safe mode |

**A hold never stops a running attempt,** because halfway is worse than either end. Somebody can also still finish or undo a [halfway](changes.md#failed-attempts) change while the hold is there. Stopping an attempt is a decision of its own.

**Who can stop one?** The operator can, or an agent that contains damage. It's also part of [stopping everything](../fdir/responses.md#safe-mode). If a program is carrying out a step, it finishes that one first. With an agent, the end comes right away, and the result of the step is `unknown` until somebody has looked.

## Open questions

1. **Does a pull that only edits a version need a verdict?** For now it does, and even a routine deployment waits for it. The proposal is no. The release had its reviews already, and a program proves that nothing else is different.
2. **Does a change to an account also keep changes away from the environments that use it?** The proposal is no. afakt shows them to the reviewer, who can add them as targets.
3. **Can two projects share a target,** such as one computer? The proposal is no, because both could alter it at once.
4. **Do actions for a fault or an alarm wait for a running attempt?** The proposal is yes, at the same target, unless they stop damage.
