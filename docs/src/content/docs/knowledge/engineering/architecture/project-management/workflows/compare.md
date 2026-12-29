---
type: Architecture
title: Comparison workflow
description: How afakt finds what no event told it, by comparing its records with the forge every ten minutes. Covers the states and moves of the workflow, its cursor, the branch rules, activities, faults, and records.
x-afakt-id: 01mb0a2by5fpmbk8sdzjk35hmg
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Comparison, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Comparison workflow

GitHub sends each webhook [only once](../../../../../../../constraints/github-webhook-sent-once.yaml), and a server at home may never get any. Because of that, this workflow gets the forge's own lists every ten minutes and looks for differences. It doesn't change any of the records that it compares. What differs goes onto one of [the two lists](index.md#the-whole-in-one-picture). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [integration service](index.md#who-starts-what), for each integration |
| ID | `compare/INTEGRATION`, with the ID of the integration's record |
| Ends | When somebody removes the integration |
| Starts | Nothing. After new entries, the integration service wakes [Read](read.md) and [Write](write.md) |

## States

![The comparison starts in waiting. After ten minutes, or when something is new, listing asks the forge about one repository. Noting then writes down what differs. If there's another repository, noting leads back to listing, and otherwise to waiting. Without an answer or without calls left, listing goes back to waiting. If the forge refuses the credentials, listing leads to locked-out, and so does waiting when another workflow got that refusal. New credentials lead from locked-out to listing.](./compare.d2)

| State | What happens |
| --- | --- |
| `waiting` | The last comparison is over, and the next one isn't due |
| `listing` | The forge lists what's open in one repository, and what has changed since the cursor |
| `noting` | afakt compares these lists with its records, and adds what differs to the list to read. After the last repository, it also looks for changes of its own that aren't outside yet |
| `locked-out` | The forge has refused the credentials |

The end isn't in the diagram, because the removal of the integration can follow any state.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The integration is there | `waiting` | Reads when the last comparison began |
| `waiting` | That was 10 minutes ago, or a repository has come that no comparison has tried yet, or the forge answers again after an outage, or a person asks for it | `listing` | Begins with the repository that has waited longest |
| `waiting` | Another workflow got a refusal of the credentials | `locked-out` | Doesn't call the forge |
| `listing` | The lists are complete | `noting` | Compares them with afakt's records |
| `listing` | Only this repository fails, or the forge no longer has it | `noting` | Notes the failure, and leaves the old cursor |
| `listing` | The forge doesn't answer, or allows no more calls | `waiting` | Goes on at the time that the forge gave, or else asks every minute whether it may |
| `listing` | The forge refuses the credentials | `locked-out` | Writes the time to the integration |
| `noting` | There's another repository | `listing` | Goes on with that one |
| `noting` | That was the last one | `waiting` | Looks at [afakt's side](#afakts-side), and writes when this comparison began and ended |
| `locked-out` | The operator has set new credentials | `listing` | Begins with the first repository |
| Any | Somebody removed the integration | The end | Leaves the old cursor |

**The ten minutes count from one beginning to the next.** afakt has to [bring in a missed change within 15 minutes](../../../../../../../requirements/server/integration-service/missed-events.yaml). That leaves 5 minutes for the comparison and the reads after it. Only deleted comments [may take a day](#deleted-comments).

**A wake alone doesn't start a comparison,** because one arrives every five minutes. The workflow looks at the times and at the integration, and goes on waiting if nothing in the second row is true.

## What it asks for

| Records | Which ones | What it finds |
| --- | --- | --- |
| Pulls that are open, with their heads, reviews, and checks | All | New ones, pushes, verdicts, results of checks, and conflicts. If a pull is open only in afakt, it has merged or closed |
| Issues that are open | All | New ones and edits. If one is open only in afakt, somebody has closed or deleted it |
| Pulls and issues that are over | Those that changed since the cursor | Edits, and those that opened and closed between two comparisons |
| Comments | Those that changed since the cursor | New ones and edits |
| Branches | The newest commit of each | Pushes, new branches, and deleted ones |
| Checks without a pull | Those on the newest commit of each target branch, and on each commit where one is `expected` or `running` | Results |
| [Rules of the target branches](#rules-of-the-target-branches) | Once a day | A missing rule |
| [All comments](#deleted-comments) | All in the repository, once a day | Deleted ones |

**The lists are cheap.** GitHub returns up to 100 records in one call. A repository with fewer than 100 open pulls and 100 open issues needs about 7 calls (a guess), so 42 in an hour. For 20 repositories, that's 840 of the [5,000 calls](../../../../../../../constraints/github-call-limit.yaml) in an hour. Only what differs needs a read of its own.

### Deleted comments

A webhook brings a deletion at once. If it got lost, the comparison finds the deletion [within a day](../../../../../../../requirements/server/integration-service/missed-events.yaml).

A list of what has changed doesn't contain a comment that's gone. afakt has to get all comments of a repository and look for those that are missing, which is too much for every ten minutes: with 10,000 comments, that's 100 calls. Work doesn't wait for a deletion either.

**The whole list is due 23 hours after the last one began.** The next comparison starts at most 10 minutes later, and 5 more are for the comparison and its reads. That makes 23 hours and 15 minutes.

### afakt's side

After the last repository, `NoteOwnChanges` looks at afakt's own records, without a call to the forge. It takes each kind that the integration syncs in that direction. A record whose version is newer than the last one that Write has stored goes onto the list of changes to send, and so does one without a link that should be outside, such as a new question or the repeat of a check. That makes up for a lost change event.

**It looks once for the whole integration,** because work items and questions don't belong to a repository. A round for each repository could find them twice or never. If a repository has failed, this look still happens. After an outage in the middle, it waits for the next comparison, because nothing could go out before that anyway.

**It leaves out a `refused` version.** That one is due again after a change to the record, or when a person sends it again.

## The cursor

The cursor is the time up to which afakt knows a repository's changes. Each repository has its own, so one that fails doesn't hold up the others.

- **It comes from the forge's clock,** and is the time when the lists began. afakt's own clock can be wrong.
- **Each comparison starts 5 minutes before it.** Some changes show up in a list a little late, and afakt can read one twice.
- **It moves in the same transaction as the new entries.** If the server ends before that, the next comparison starts from the old one. Afterward, the entries are on the list, and nothing depends on the cursor. The time of the last whole list of comments moves in the same way.
- **Without a cursor, a comparison takes only what's open.** That's the case for a new repository. Pulls and issues that ended before afakt came stay outside.

**A screen can say how old a copy is.** That's the time of the last finished comparison, or that of the oldest entry on the list to read if it's older (proposed). The comparison alone isn't enough, because its entries still have to be read.

## Rules of the target branches

The [pull workflow](../../work-management/workflows/pull.md#faults) relies on branch rules that require afakt's check. When a repository joins the project, and then once a day, the comparison reads them. For each target branch, it writes to the repository's record whether the rules require the check. A rule also has to accept the check only from afakt's own app.

Is a rule missing? Then the operator gets a [question](../../work-management/questions.md) with the setting to correct. The work service also wakes the open pulls of that repository, and their workflows leave automatic merging off until the record says otherwise.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `NextRepository` | Reads the integration, its repositories, their cursors, and what's due only once a day | It only reads |
| `ListChanges` | Gets one list from the forge, page by page, and stores it for `NoteDifferences`. It sends a heartbeat with each page | It starts again with the first page |
| `NoteDifferences` | Compares the lists with afakt's records. One transaction adds the entries to the list to read and moves the cursor | It finds the entries |
| `NoteOwnChanges` | Compares the versions of [afakt's own records](#afakts-side) with the last ones outside, and adds entries to the list of changes to send | It finds the entries |
| `ReadRules`, `StoreRules` | Read the branch rules, and store what they require. `StoreRules` also writes the question about a missing rule | They find the same rules and the same question |
| `FinishComparison` | Writes when the comparison began and ended | The times are there already |
| `NoteRefusal` | The same as [for Read](read.md#activities) | |

**An incomplete list is an error, and never a short list.** `ListChanges` has to get to the last page before anything counts. Otherwise, each pull on a missing page would look as if it had closed. Even then, the comparison only adds an entry, and Read asks for the pull itself.

## Waits

| It waits for | Ends with | Limit |
| --- | --- | --- |
| The next comparison | A timer | 10 minutes after the last one began |
| The forge, when it's down or allows no more calls | The time from the forge, or a look every minute | [1 hour, and then the operator hears about it](../../work-management/faults.md#open-questions) |
| New credentials | A wake after the change | None. The alarm goes off at once |

## Pause, stop, and failure

As [the overview](index.md#pauses-stops-and-cancellation) says, it goes on during a pause and in safe mode. What if the workflow fails? The next run finds the cursors, and begins with the repository that has waited longest.

## Records

It writes entries on both lists, the cursors, the times of the comparison and of the looks that are due once a day, and what the branch rules require. If a [rule is missing](#rules-of-the-target-branches), the question to the operator comes from here too. That's the only record of work that it writes. It never writes a pull, an item, or anything else that it compares.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The cursor moves although a change is missing | afakt never hears about it, unless the record is open or changes again | A test for each way to fail between the list and the entries | The cursor and the entries are one transaction | 3 × 1 = 3 |
| No comparison finishes for an hour | Records get out of date | The time of the last one | Raise [the alarm](../../work-management/faults.md#alarms), if the forge answers | 2 × 2 = 4 |
| A comparison and its reads take longer than 5 minutes | A missed change comes in after the 15 minutes | Both times in the record | Show it with the integration | 1 × 2 = 2 |
| Webhooks have stopped, and nobody notices | Each change arrives up to 15 minutes late | Changes older than 5 minutes that came without an event | Count them for the [alarm of the receiver](../../github-webhooks/receiving.md#faults) | 1 × 3 = 3 |
| Somebody has removed the rule that requires afakt's check | Pulls could merge without a review | `ReadRules`, up to a day later | Ask the operator. Until the next look, only `CompareMerge` [finds such a merge](../../work-management/workflows/pull.md#faults) | 3 × 2 = 6, critical |

## Open questions

1. **Does afakt compare less often where webhooks work?** The proposal is no. One interval is easier to test, and the calls are there.
