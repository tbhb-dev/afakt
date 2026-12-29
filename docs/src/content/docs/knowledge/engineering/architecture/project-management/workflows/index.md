---
type: Index
title: Workflows of project management
description: How Temporal workflows keep afakt's records and a forge in step. Covers who starts which workflow, how a change on the forge wakes the work that waits for it, and what works without a workflow.
status: draft
updated: "2026-12-29"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of project management

An [integration](../integrations.md) connects a [project](../index.md) to a forge, and Temporal workflows keep both sides in step. They read what happened on the forge and send afakt's own changes there. Some events never arrive, and to make up for those, another one compares the two sides every ten minutes. It's all a proposal, without any code.

| Workflow | One run takes care of | It ends when |
| --- | --- | --- |
| [Read](read.md) | The outside records of one integration that afakt has to read | Somebody removes the integration |
| [Comparison](compare.md) | The regular comparison of one integration with its forge | The same |
| [Write](write.md) | The changes that wait for one integration | The same |

**Each integration has one of each, and not one for each record.** The credentials, the limits for calls, and an outage all belong to the integration. GitHub also asks its clients to [send one request after the other](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api). One workflow can keep to that, but a hundred at once would need somebody to coordinate them.

No agent works in any of them, so none creates one. They only bring in what others have written, and the workflows of [work management](../../work-management/workflows/index.md) decide what follows.

## The whole in one picture

![An external event from the forge goes to the integration service, which adds the record to the list to read. Read takes it from there and changes afakt's records, and the work service sees that change. The integration service also adds afakt's own changes to the list of changes to send, from which Write brings them to the forge. For the comparison, the forge lists its records, and whatever is new on one side goes onto the list for the other. Dashed lines mark the forge and both services, because they aren't workflows.](./flow.d2)

The parts work together through lists in afakt's database:

| List | One entry stands for | Who adds to it | Who takes from it |
| --- | --- | --- | --- |
| The list to read (proposed) | One outside record that may differ from afakt's | The integration service after an external event, the comparison, Write, and Read itself for a missing parent | Read |
| The [list of changes to send](../integrations.md#events-from-outside) | One record of afakt's whose newest version isn't outside yet, or one [repeat of a check](../../work-management/workflows/index.md#a-failed-check-on-a-target-branch) on a target branch | The integration service after a change event, the comparison, and Read when it refuses an edit | Write |

**A record is on each list once at most.** Repeated events about a pull make one entry, and so do repeated edits of a text. Each entry says where to look, and never what's there.

**Only a finished step removes an entry.** After a crash, the next run finds it on the list. If an event never arrives, the comparison adds the entry later.

## Who starts what

| Start | Only starter | When |
| --- | --- | --- |
| Read, comparison, or write workflow | The integration service | The integration is there, and its workflow isn't |

These workflows don't start any others. A new pull gets its workflow [from the work service](../../work-management/workflows/index.md#who-starts-what), and so does a new item or a question. The work service does the same for a record from Read as for one that a person made in afakt.

The [shared rules](../../work-management/workflows/index.md#how-they-work) of the workflows in work management hold here too. In this area, they mean:

- **`wake` is the only signal,** and it also starts a missing workflow. The integration service sends it after each new entry, and after a change to the integration, such as new credentials.
- **Every five minutes, the integration service wakes all three** for each integration, like the look at everything open. A workflow that has nothing to do goes on waiting.
- **The ID contains the ID of the integration,** as in `read/INTEGRATION`. Temporal then refuses a second one.
- **The records decide.** On each wake, a workflow reads its list and the integration, and nothing in its memory counts more than that.

They run on the Temporal worker in the server. Now and then, each one starts over with an empty history, between two entries.

## Wakes after a change on the forge

Workflows outside this area never see an event from the forge. Read changes the records. The work service then sends a wake, as after any other change, to the workflow of the record and to those that [wait for it](../../work-management/waiting.md).

| On the forge | What Read changes in afakt | What gets a wake |
| --- | --- | --- |
| Somebody opens a pull | A new pull with its head | The pull workflow, which the work service starts |
| Somebody pushes to a pull | The head | The workflow of that pull |
| A check ends | The check on its commit | The pull's workflow. For a merged commit, also the items that [wait to verify it](../../work-management/workflows/work-item.md#signals-and-waits). For the newest commit of a target branch, also the pulls for that branch. If the check failed there, the work service [has it repeated](../../work-management/workflows/index.md#a-failed-check-on-a-target-branch) |
| Somebody gives a verdict | A finished review with its verdict | The workflow of that pull |
| The pull enters or leaves the queue | The merge, and later its tested commit | The workflow of that pull |
| A pull merges or closes | The state of the pull and of its merge | The workflows of the pull, of its items, and of the pulls that it blocks. If the pull is a step of an [attempt](../../change-management/changes.md#attempts), also that attempt |
| A pull with configuration files merges, and it isn't part of an attempt | The same, and a [new change](read.md#merges-of-configuration-files) that applies the commit | The same, and the change, whose workflow the work service starts |
| A push to a branch | The newest commit in the branch's record | The pulls for that branch, since they may have a conflict now |
| Somebody opens an issue | A new work item. A stranger's waits until a person accepts it | Its workflow, which starts nothing before that |
| Somebody edits or closes an issue | The work item, if [the person may do that](read.md#edits-that-need-a-right) | The item |
| A person answers in a comment | An answer | The question |

**A push can also start the build of a workspace image.** That's up to the design of [workspaces](../../workspaces/contents.md#workspace-images). It begins with the change to the branch's record, and so it works after a lost webhook too.

## Who calls the forge

Each kind of call has one place. Work management keeps the calls that it already makes, and so does change management:

| Call | Where |
| --- | --- |
| Reads after an event or a comparison | Read, and the lists in the comparison |
| Issues of questions and work items, comments, and edits to the title or the description of a pull | [Write](write.md) |
| The repeat of a failed check on a target branch | [Write](write.md), once the [work service](../../work-management/workflows/index.md#a-failed-check-on-a-target-branch) has recorded it. A pull isn't necessary |
| Commits, pushes, and new pulls for work items | [Build](../../work-management/workflows/build.md#activities) |
| A commit and a new pull for a step of an attempt or for its way back, such as a new version number in a configuration file. Closing that pull too | The workflow of that [attempt](../../change-management/changes.md#attempts) |
| afakt's check, automatic merging, the merge queue, repeated checks of a pull's own head, and merges of the target branch into it | [Pull](../../work-management/workflows/pull.md#activities), which also reads the pull before such a step |
| Reads and steps at the [target](../../change-management/environments.md#targets) of a change | The workflows of change management, through [integrations that aren't forges](#integrations-that-arent-forges) |
| Publications and incidents | Workflows of [release management](../../release-management/workflows/index.md) and [incident management](../../incident-management/workflows/index.md) |

**A build or an attempt opens each pull of afakt's own,** and never both. From then on, the two kinds are the same here. Read brings in what happens to them, and the pull workflow takes care of the check and the merge.

**All calls to a forge use one port,** with an adapter for GitHub and a stand-in for tests. The adapter alone knows GitHub's terms and limits. For another forge, only the adapter would be new.

**An adapter never waits by itself.** If the forge allows no more calls for now, the activity ends at once with the time when the next one may go out. The workflow keeps that time, so a limit doesn't hold a place on the worker.

**A refusal of the credentials counts for every caller.** GitHub's tokens [work for one hour](../../../../../../../constraints/github-token-one-hour.yaml). After a refusal, the adapter first gets a new one and tries once more. If the forge refuses that too, the integration's record says so (proposed). From then on, the port refuses every call with these credentials, also one from another workflow. That leads to the [alarm for the operator](../../work-management/faults.md#alarms). New credentials remove the note, and the integration service wakes all three workflows.

## Integrations that aren't forges

The [target](../../change-management/environments.md#targets) of a change can be an environment behind Argo CD, for example. That takes an integration too, but not the port for forges. afakt starts with GitHub alone, so this part comes with the first integration of that kind (proposed):

| What happens | What this side does |
| --- | --- |
| A change workflow reads a target, or an attempt does something there, such as a step, its check, or the end of a step after a stop | The adapter makes the call for that workflow at once. Write and its list have no part in it, because an attempt has to know the result before its next step |
| Somebody has to know what a step does, and who may allow it | The adapter has a list of its operations. For each one, it says what change management needs to decide that. An operation that isn't on the list is up to the operator |
| A target reports something, or a comparison finds it different | Read stores what's there now |
| That target belongs to an attempt at the moment | The work service wakes the attempt, which judges it with its own check. Read doesn't write a change |
| No attempt has left it like that | Read writes a change that's [already `done`](../../change-management/changes.md#changes-from-outside), in the same transaction. It starts nothing |

- **Such an integration has Read and the comparison.** It has a Write workflow only if records of afakt's sync there. In the comparison, a target takes the place of a repository, and doesn't need a cursor, because afakt always reads the whole state.
- **The rules for calls are the same as at a forge.** An adapter never waits, and a refusal of the credentials counts for every caller.
- **Safe mode is up to whoever calls.** An attempt asks before each step, as Write does before each call.

## What works without a workflow

- **Projects and products.** To create or change one is a write to afakt's database, in the request of whoever does it. It doesn't have to wait for anybody, and a restart can't leave it half done.
- **Adding or removing an integration or a repository.** That's a write as well. The wake after it has the comparison bring in a new repository.
- **Taking in an event.** The integration service reads it from NATS and finds the project. Then it adds an entry to the list to read, and only after that confirms the event. If the server ends before the last step, NATS [sends the event again](../../events/delivery.md#readers-that-were-away). [GitHub webhooks](../../github-webhooks/index.md) has the way up to there.
- **Judging an edit.** Whether a person may do something in afakt is a check of the work service, in the same transaction as the change.

## Pauses, stops, and cancellation

| What happens | Read | Comparison | Write |
| --- | --- | --- | --- |
| Somebody pauses a work item or a pull | Goes on. The change counts [after the pause](../../work-management/waiting.md#pauses) | Goes on | Goes on, because a pause is about launches and merges, and people should still see what's written |
| The operator stops everything | Goes on. In [safe mode](../../fdir/responses.md#safe-mode), afakt still updates its records, and nothing starts because of them | Goes on | Finishes the call that's under way, and doesn't make another one until the operator ends safe mode. It reads the switch [right before each call](write.md#before-a-text-goes-out) |
| Somebody removes the integration | Finishes its entry, and ends | Ends without a new cursor | Finishes its call, and ends. The rest of the list goes |

**Nobody cancels one of these workflows by hand.** The next wake would start it again. If Temporal cancels one anyway, it does what the last row says, and the next run goes on with the list.

**After a stop, Write compares again.** Some changes may no longer be true by then, and those never go out.

A stop doesn't depend on Write. Taking back afakt's checks and emptying the merge queue is [the pull workflow's part](../../work-management/workflows/pull.md#pauses-and-stops).

## Time limits

The [limits of work management](../../work-management/workflows/index.md#time-limits) apply, with one exception. For one entry of a list, all tries together get 1 minute and not 10, because one bad record would otherwise hold up all the others. The entry stays on its list.

**After the last try, the workflow looks whether only this record fails** (proposed). `CheckRepository` reads the repository of the record once. If that works, the entry has failed. It waits for 10 minutes, and the workflow goes on with the others. After the third failure in a row, it's due again only once something renews it, such as an event or the next comparison.

What if the repository doesn't answer either? Then the forge is down, and the whole workflow waits. That doesn't count as a failure of the entry.

**When the forge doesn't answer at all,** the [breaker](../../fdir/resilience.md#circuit-breakers) opens, and further calls fail at once. The workflows then ask every minute [if they may go on](../../fdir/workflows.md#after-the-last-try).

## Common faults

Each of the workflows can have these, next to the [common faults](../../work-management/workflows/index.md#common-faults) of work management. The scores mean the same as [there](../../work-management/faults.md#faults), and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The forge says that it doesn't know a record, although only the credentials can't see it | afakt takes a pull or an issue for deleted, and work stops or finishes without it | A second read, of the repository itself | Mark a record as gone only if the same credentials can read its repository | 3 × 2 = 6, critical |
| One entry fails each time | That record stays out of date | Its count of failures in a row, without those from an outage | Go on with the others after each one. After the third, show the entry with the integration, and try it again after the next event or comparison | 1 × 2 = 2 |
| A list grows faster than its workflow works | Changes arrive late on one side | The age of the oldest entry | Take the [important ones first](read.md#order-and-share), and show the age | 1 × 2 = 2 |
| The server ends between a change and its wake | The next step starts late | The wake every five minutes | None, because the entry is still there | 1 × 2 = 2 |

## Gaps in the model

The model of [integrations](../integrations.md) lacks some parts that the workflows need. Each one is a proposal:

| Gap | Proposal |
| --- | --- |
| Where does afakt keep what it still has to read? | In a list to read, with the kind, the outside ID, the time, the reason, and the failures in a row |
| How does afakt read a [comment before its issue](read.md#moves)? | The comment's entry has a link to the entry of the issue, and isn't due before that one is over |
| [How far back](compare.md#the-cursor) does a comparison look? | Each repository of an integration has a cursor |
| When did afakt last look for [deleted comments](compare.md#deleted-comments)? | Each repository has the time when its last whole list of comments began |
| In which repository does afakt open the issue of a question or a work item? | The integration has a setting for each of the two kinds |
| Does a merged pull [need a change](read.md#merges-of-configuration-files)? | A target's record says in which repository, branch, and folder its configuration files are. An attempt has a link to each of its pulls |
| Which text did a person [accept from a stranger](read.md#strangers)? | The acceptance is for one version, and fails if that's no longer the newest |
| How does afakt recognize [an outside account](read.md#edits-that-need-a-right)? | By the number that the forge gave it, because somebody else can take over an old name |
| What becomes of a change that the forge [doesn't take](write.md#moves)? | The entry is `refused`, with the reason. A change to the record ends that, and so does a person who sends it again |
| Do the branch rules [require afakt's check](compare.md#rules-of-the-target-branches)? | The repository's record has the answer, with the time |
| When did the forge [refuse the credentials](#who-calls-the-forge)? | The integration's record has the time |

## Open questions

1. **Does Write hold everything back in safe mode?** The proposal is yes. Nobody can take back what a public place has shown, and afakt's records may be wrong at that moment. During that time, a question doesn't become an issue, but the operator still finds it in afakt.
2. **Is one read at a time fast enough?** At a guess of 200 milliseconds for each, that makes 300 in a minute, which is the most that [the share for webhooks](../../github-webhooks/receiving.md#calls-to-github) allows anyway. Only use can show whether it's enough.
