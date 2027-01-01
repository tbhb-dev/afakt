---
type: Architecture
title: Requests in the comparison workflow
description: Which lists the comparison gets from the forge, how far its cursor moves, and which branch rules it looks at.
x-afakt-id: 01mb12wmp4egtsfe6jyvfs6kaj
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Requests, order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/integration-service/missed-events.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Requests in the comparison workflow

This page says what the [comparison workflow](index.md) gets from the forge, and how it finds what differs.

## What it asks for

| Records | Which ones | What it finds |
| --- | --- | --- |
| Pulls that are open, with their heads, reviews, and checks | All | New ones, pushes, verdicts, results of checks, and conflicts. If a pull is open only in afakt, it has merged or closed |
| Issues that are open | All | New ones and edits. If one is open only in afakt, somebody has closed or deleted it |
| Pulls and issues that are over | Those that changed since the cursor | Edits, and those that opened and closed between two comparisons |
| Comments | Those that changed since the cursor | New ones and edits |
| Branches | The newest commit of each | Pushes, new branches, and deleted ones |
| Checks without a pull | Those on the newest commit of each target branch, and on each commit where one is `Expected` or `Running` | Results |
| [Rules of the target branches](#rules-of-the-target-branches) | Once a day, and each time for every target branch with an open pull | A missing rule, and the checks that a branch requires |
| [All comments](#deleted-comments) | All in the repository, once a day | Deleted ones |

**The lists are cheap.** GitHub returns up to 100 records in one call. A repository with fewer than 100 open pulls and 100 open issues needs about 7 calls (a guess), so 42 in an hour. For 20 repositories, that's 840 of the [5,000 calls](../../../../../../../../constraints/github-call-limit.yaml) in an hour. Only what differs needs a read of its own.

### Deleted comments

A webhook brings a deletion at once. If it got lost, the comparison finds the deletion [within a day](../../../../../../../../requirements/server/integration-service/missed-events.yaml).

A list of what has changed doesn't contain a comment that's gone. afakt has to get all comments of a repository and look for those that are missing, which is too much for every ten minutes: with 10,000 comments, that's 100 calls. Work doesn't wait for a deletion either.

**The whole list is due 23 hours after the last one began.** The next comparison starts at most 10 minutes later, and 5 more are for the comparison and its reads. That makes 23 hours and 15 minutes.

### afakt's side

After the last repository, `NoteOwnChanges` looks at afakt's own records, without a call to the forge. It takes each kind that the integration syncs in that direction. A record whose version is newer than the last one that Write has stored goes onto the list of changes to send, and so does one without a link that should be outside, such as a new question or the repeat of a check. That makes up for a lost change event.

**It looks once for the whole integration,** because work items and questions don't belong to a repository. A round for each repository could find them twice or never. If a repository has failed, this look still happens. After an outage in the middle, it waits for the next comparison, because nothing could go out before that anyway.

**Without a repository, there's nothing to compare yet.** Before an integration gets its first repository, both the comparison and this look wait (proposed), because an issue needs a repository too. The first one starts a comparison at once, and the look then finds everything from before.

**It leaves out a `Refused` version.** That one is due again after a change to the record, or when a person sends it again.

## The cursor

The cursor is the time up to which afakt knows a repository's changes. Each repository has its own, so one that fails doesn't hold up the others.

- **It comes from the forge's clock,** and is the time when the lists began. afakt's own clock can be wrong.
- **Each comparison starts 5 minutes before it.** Some changes show up in a list a little late, and afakt can read one twice.
- **It moves in the same transaction as the new entries.** If the server ends before that, the next comparison starts from the old one. Afterward, the entries are on the list, and nothing depends on the cursor. The time of the last whole list of comments moves in the same way.
- **Without a cursor, a comparison takes only what's open.** That's the case for a new repository. Pulls and issues that ended before afakt came stay outside.

**A screen can say how old a copy is.** That's the time of the last finished comparison, or that of the oldest entry on the list to read if it's older (proposed). The comparison alone isn't enough, because its entries still have to be read.

## Rules of the target branches

The [pull workflow](../../../work-management/workflows/pull/faults.md#faults) relies on branch rules that require afakt's check. When a repository joins the project, and then once a day, the comparison reads them. Each comparison also reads them again if a target branch has an open pull. It writes to the repository's record, for each target branch, whether the rules require the check. To count, a rule also has to accept the check only from afakt's own app. Beside that, the record of the branch keeps [the checks that the rules require](../../integration-service/calls.md#facts-about-github) (proposed).

Is a rule missing? Then the operator gets a [request](../../../request-management/requests.md#kinds) of the kind `Action`, with the setting to correct. A later comparison finds the open one, and doesn't file another. The work service also wakes the open pulls of that repository, and their workflows leave automatic merging off until the record says otherwise.
