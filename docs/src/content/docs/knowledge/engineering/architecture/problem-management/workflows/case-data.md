---
type: Architecture
title: Case data workflow
description: How afakt copies the logs and measurements of a failure before they expire, and when it deletes the copy. Covers the failures that get one, the sources, the moves of the workflow, its activities, waits, faults, and records.
x-afakt-id: 01mb0e7jkyfcvvd3j3pntb4xyg
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:00Z"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Case data, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Case data workflow

An investigation can start weeks after the failure, and by then a product has often deleted its logs. This workflow copies them in time, without what looks like a secret. Once nobody needs the copy, it's deleted. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), which writes the record of the copy in the same transaction as the failure |
| ID | `case-data/COPY`, with the ID of the copy's record |
| Ends | With the copy `deleted` |
| Starts | Nothing. It has no agents, because a program can do this work |

## Which failures get a copy

| Failure | When the copy begins |
| --- | --- |
| An incident | When it opens. A daily part follows for as long as it's open, and the last one when it's `restored` |
| A failed launch or merge | At once |
| A failed check | Once the failure [counts](../problems.md#cases), because it passed on the same commit or ran on a target branch (proposed). Most failed checks only do their job |
| A suspicion | None. There's no failure to copy from |

**There's no other copy of an incident's logs.** The incident workflow doesn't make one. It waits for the first part of this copy before a step that would destroy logs. After a minute, the step goes ahead in any case.

The problem workflow can't make the copy, because a failure needs one before anybody knows whether it's a case.

## Sources

| Source | What the copy has |
| --- | --- |
| The product's logs | The lines from an hour before the failure to its end. They come from the environment or the workload where it happened |
| Measurements | The same time, for the product and the computer that it ran on |
| A launch | Only what its [result](../../../../../../../requirements/server/result-without-worker.yaml) doesn't have, such as the log of the worker |
| A check or a merge | The log from the forge |

- **Each source has a size limit** of 200 MB (proposed). Above that, the lines closest to the failure stay, and the record says what's missing.
- **A source says how long it keeps its data.** The copy tries until then. If nobody knows the time, that's a day.
- **What's missing is in the record.** An investigation then sees a gap, and doesn't take it for silence.

### Secrets

`CopySource` replaces what looks like a secret before it stores anything, as the page about [investigations](../causes.md#an-investigation) proposes. Only the kind of secret stays. The version with the secret is never on a disk of the server.

If there was one, the workflow writes a `defect` for the product, because a log should never have a secret. It has the source and the kind, and never the value. If there's an open `defect` for the same source and kind, that one is enough.

## States

![A copy starts in copying. Once every source is copied or marked as missing, it's kept. From there, it goes back to copying once a day while an incident is open, and a last time when the incident is restored. After 90 days without a use, the copy is deleted.](./case-data.d2)

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The copy's record is there | `copying` | Runs `CopySource` for each source that the copy doesn't have yet |
| `copying` | The copy has each source, or the time of the missing ones is over | `kept` | Stores what's missing |
| `kept` | A day has passed, and the incident is still open | `copying` | Copies what's new since the last part |
| `kept` | The incident is `restored`, and the copy has no part from after that | `copying` | Copies the last part |
| `kept` | The copy [is no longer in use](#the-end-of-a-copy) | `deleted` | Runs `DeleteCopy` |
| Any | The operator deletes the copy with a command | `deleted` | Deletes what's left of the files |

The diagram leaves out the last row.

## The end of a copy

These need a copy:

- an incident that isn't `closed` or `dismissed`,
- a problem that's `open` or `accepted` and has the failure as a case. An accepted one opens again on its date at the latest.

**The copy goes 90 days after the last of these has ended,** or 90 days after the failure if there was none (proposed). A second failure within 90 days [opens a problem](index.md#the-first-case), and needs the data of the first. Besides, a `solved` problem can open again soon. The next investigation then starts from the same data as the last one.

The record stays with the size, the sources, and the time of the deletion. An old explanation then has links to data that's gone, and says so.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadCopy` | Reads the copy with its failure, and the incidents and problems that need it | It only reads |
| `CopySource` | Reads one source, and stores it without what looks like a secret | It finds the parts that are there, and goes on after them |
| `ReportSecret` | Writes the `defect` | It finds the open one |
| `DeleteCopy` | Checks again that nothing needs the copy, and marks it `deleted` in one transaction. Then it deletes the files | It finds the mark, and deletes what's left |

## Signals and waits

`wake` comes when the incident changes its state, and when a problem gets the failure as a case or ends.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A source that doesn't answer | The next try, with a longer wait each time, up to an hour | Until the source has deleted the data |
| The next day of an open incident | A timer | None |
| The end of everything that needs the copy | A wake, and then a timer of 90 days | None |

## Pause, stop, and failure

- **A pause of the problem doesn't stop a copy,** and neither does safe mode, unless the database is its cause. The data would otherwise expire while somebody thinks.
- **Nobody can cancel a copy.** The next wake starts it again. An operator who wants the data gone deletes the copy with a command, and the workflow ends.
- **After a failure,** the next run finds the parts that are there, and copies the rest.

## Records

It writes the copy with its parts and gaps, and the `defect` for a secret. It never writes a case or a problem.

## Faults

The [common faults](../../work-management/workflows/index.md#common-faults) can happen here too, with the same kind of scores.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The patterns miss a secret | It's in the copy, and an agent reads it | Nothing certain. The check of the agent's text before it leaves afakt finds some | The operator deletes the copy and replaces the secret | 4 × 2 = 8, critical |
| The source deletes the data before the first try | The investigation has a gap | The record of the copy | Record the gap. A work item can then make the source keep its data for longer | 2 × 2 = 4 |
| Copies fill the disk | The server can't store anything | The fault [The Mac's disk fills up](../../../faults/mac-disk-full.md) | Take no new parts. Never delete a copy that something needs | 3 × 2 = 6, critical |
| A failure arrives for each launch of a night | Hundreds of copies of the same thing | The number of copies for the same failure | After 10 copies of one [kind of failure](index.md#gaps-in-the-model) in a day, only the record stays, without data (proposed) | 2 × 2 = 4 |
| `DeleteCopy` runs while a problem opens for the failure | The first case has no data | `DeleteCopy` and `AddCase` can't both change the copy at once | The later one sees the result of the first | 1 × 1 = 1 |

## Open questions

1. **Is an hour before the failure enough?** The proposal is yes at first. A slow leak takes longer, but the copy can take in more of the measurements, because they're small.
2. **Does the operator want a copy of logs with other people's data?** afakt itself has only the operator's. A product with other users would need a rule of its own.
