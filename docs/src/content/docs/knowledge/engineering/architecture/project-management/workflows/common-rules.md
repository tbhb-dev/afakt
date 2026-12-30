---
type: Architecture
title: Common rules of the project management workflows
description: Who calls the forge, how a change there wakes the work that waits for it, and pauses, stops, and time limits.
x-afakt-id: 01mb12wmv6e9m86vhy0tm2ctdx
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Common rules, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Common rules of the project management workflows

This page has the rules that the [workflows of project management](index.md) share.

## Wakes after a change on the forge

Workflows outside this area never see an event from the forge. Read changes the records. The work service then sends a wake, as after any other change, to the workflow of the record and to those that [wait for it](../../work-management/waiting.md).

| On the forge | What Read changes in afakt | What gets a wake |
| --- | --- | --- |
| Somebody opens a pull | A new pull with its head | The pull workflow, which the work service starts |
| Somebody pushes to a pull | The head | The workflow of that pull |
| A check ends | The check on its commit | The pull's workflow. For a merged commit, also the items that [wait to verify it](../../work-management/workflows/work-item/activities.md#signals-and-waits). For the newest commit of a target branch, also the pulls for that branch. If the check failed there, the work service [has it repeated](../../work-management/workflows/index.md#a-failed-check-on-a-target-branch) |
| Somebody gives a verdict | A finished review with its verdict | The workflow of that pull |
| The pull enters or leaves the queue | The merge, and later its tested commit | The workflow of that pull |
| A pull merges or closes | The state of the pull and of its merge | The workflows of the pull, of its items, and of the pulls that it blocks. If the pull is a step of an [attempt](../../change-management/changes.md#attempts), also that attempt |
| A pull with configuration files merges, and it isn't part of an attempt | The same, and a [new change](read/storing.md#merges-of-configuration-files) that applies the commit | The same, and the change, whose workflow the work service starts |
| A push to a branch | The newest commit in the branch's record | The pulls for that branch, since they may have a conflict now |
| Somebody opens an issue | A new work item, or a [request](../../request-management/handling.md#strangers) if a stranger opens it | The item's workflow. For a stranger's issue, only after a person accepts it |
| Somebody edits or closes an issue | The work item or request, if [the person may do that](read/storing.md#edits-that-need-a-right) | The item or request |
| A person answers in a comment | An answer | The question |

**A push can also start the build of a workspace image.** That's up to the design of [workspaces](../../workspaces/contents.md#workspace-images). It begins with the change to the branch's record, and so it works after a lost webhook too.

## Who calls the forge

Each kind of call has one place. Work management keeps the calls that it already makes, and so does change management:

| Call | Where |
| --- | --- |
| Reads after an event or a comparison | Read, and the lists in the comparison |
| Issues of questions, work items, and requests, comments, and edits to the title or the description of a pull | [Write](write/index.md) |
| The repeat of a failed check on a target branch | [Write](write/index.md), once the [work service](../../work-management/workflows/index.md#a-failed-check-on-a-target-branch) has recorded it. A pull isn't necessary |
| Commits, pushes, and new pulls of a build | [Build](../../work-management/workflows/build/activities.md#activities) |
| A commit and a new pull for a step of an attempt or for its way back, such as a new version number in a configuration file. Closing that pull too | The workflow of that [attempt](../../change-management/changes.md#attempts) |
| afakt's check, automatic merging, the merge queue, repeated checks of a pull's own head, and merges of the target branch into it | [Pull](../../work-management/workflows/pull/activities.md#activities), which also reads the pull before such a step |
| Reads and steps at the [target](../../change-management/environments.md#targets) of a change | The workflows of change management, through [integrations that aren't forges](index.md#integrations-that-arent-forges) |
| Publications and incidents | Workflows of [release management](../../release-management/workflows/index.md) and [incident management](../../incident-management/workflows/index.md) |

**A build or an attempt opens each pull of afakt's own,** and never both. From then on, the two kinds are the same here. Read brings in what happens to them, and the pull workflow takes care of the check and the merge.

**All calls to a forge use [one port](../integration-service/calls.md),** with an adapter for GitHub and a stand-in for tests. The adapter alone knows GitHub's terms and limits. For another forge, only the adapter would be new.

**An adapter never waits for a limit or an outage.** If the forge allows no more calls for now, the activity ends at once with the time when the next one may go out. The workflow keeps that time, so a limit doesn't hold a place on the worker. A caller can wait some seconds for its turn, while the [limiter](../integration-service/calls.md#the-limiter) has another request of the installation open.

**A refusal of the credentials counts for every caller.** GitHub's tokens [work for one hour](../../../../../../../constraints/github-token-one-hour.yaml). After a refusal, the adapter first gets a new one and tries once more. If the forge refuses that too, the installation says so. A refused key of the App goes on the forge connection (proposed). From then on, the port refuses every call with these credentials, also one from another workflow, except for one try every ten minutes. That leads to the [alarm for the operator](../../work-management/faults.md#alarms). A try that works removes the mark, and so does a new key. The integration service then wakes the workflows of each integration that used it. [Calls](../integration-service/calls.md#errors) has the cases.

## Pauses, stops, and cancellation

| What happens | Read | Comparison | Write |
| --- | --- | --- | --- |
| Somebody pauses a work item or a pull | Goes on. The change counts [after the pause](../../work-management/waiting.md#pauses) | Goes on | Goes on, because a pause is about launches and merges, and people should still see what's written |
| The operator stops everything | Goes on. In [safe mode](../../fdir/responses.md#safe-mode), afakt still updates its records, and nothing starts because of them | Goes on | Finishes the call that's under way, and doesn't make another one until the operator ends safe mode. It reads the switch [right before each call](write/sending.md#before-a-text-goes-out) |
| Somebody removes the integration | Finishes its entry, and ends | Ends without a new cursor | Finishes its call, and ends. The rest of the list goes |

**Nobody cancels one of these workflows by hand.** The next wake would start it again. If Temporal cancels one anyway, it does what the last row says, and the next run goes on with the list.

**After a stop, Write compares again.** Some changes may no longer be true by then, and those never go out.

A stop doesn't depend on Write. Taking back afakt's checks and emptying the merge queue is [the pull workflow's part](../../work-management/workflows/pull/faults.md#pauses-and-stops).

## Time limits

The [limits of work management](../../work-management/workflows/common-rules.md#time-limits) apply, with one exception. For one entry of a list, all tries together get 1 minute and not 10, because one bad record would otherwise hold up all the others. The entry stays on its list.

**After the last try, the workflow looks whether only this record fails** (proposed). `CheckRepository` reads the repository of the record once. If that works, the entry has failed. It waits for 10 minutes, and the workflow goes on with the others. After the third failure in a row, it's due again only once something renews it, such as an event or the next comparison.

What if the repository doesn't answer either? Then the forge is down, and the whole workflow waits. That doesn't count as a failure of the entry.

**When the forge doesn't answer at all,** the [breaker](../../fdir/resilience.md#circuit-breakers) in the limiter opens, and further calls fail at once. The workflows then ask every minute [if they may go on](../../fdir/workflows.md#after-the-last-try).
