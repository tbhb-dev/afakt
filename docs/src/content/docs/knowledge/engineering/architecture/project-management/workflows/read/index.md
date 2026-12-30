---
type: Architecture
title: Read workflow
description: How afakt reads records from a forge and stores what changed, with the states, moves, order, and share of the workflow.
x-afakt-id: 01mb0a2by5f4d8t6xcbm4pfq4e
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Read workflow

This workflow reads outside records one after the other, and changes afakt's own where they differ. It never relies on what an event said. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [integration service](../index.md#who-starts-what), for each integration |
| ID | `read/INTEGRATION`, with the ID of the integration's record |
| Ends | When somebody removes the integration |
| Starts | Nothing. The [work service](../common-rules.md#wakes-after-a-change-on-the-forge) wakes whatever waits for a changed record |

These pages have the rest:

- [Storing](storing.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![Read starts in waiting. When a record is due, reading gets it from the forge, and storing changes afakt's records. After that, it's waiting again, also if storing had to set the entry aside. Without an answer, or if only this record fails, reading goes back to waiting. If the forge refuses the credentials, reading leads to locked-out, and so does waiting when another workflow got that refusal. Once the port has removed the mark of the refusal, locked-out leads to waiting.](./states.d2)

| State | What happens |
| --- | --- |
| `waiting` | The list doesn't have an entry that's due, the calls have run out, or the forge doesn't answer |
| `reading` | The adapter gets one record. Its history and the accounts behind it come along |
| `storing` | afakt compares it with its own record, and changes that |
| `locked-out` | The forge has refused the credentials |

The end isn't in the diagram, because the removal of the integration can follow any state.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The integration is there | `waiting` | Reads the list |
| `waiting` | An entry is due, and there's a call for it | `reading` | Takes the [first in the order](#order-and-share) |
| `waiting` | Another workflow got a refusal of the credentials | `locked-out` | Doesn't call the forge |
| `reading` | The forge has answered | `storing` | Hands over a reference to the answer, because text from outside [doesn't go into the history](../../../workloads/launchers.md#content-stays-out-of-workflows) |
| `reading` | The forge doesn't have the record | `storing` | Reads the repository too, and counts the record as gone only if that works |
| `reading` | The forge doesn't answer, or allows no more calls | `waiting` | Stops for all entries. It goes on at the time that the forge gave, or else asks every minute whether it may. The entry keeps its place, and this doesn't count as a failure of it |
| `reading` or `storing` | [Only this record fails](../common-rules.md#time-limits) | `waiting` | Sets the entry aside for 10 minutes, and goes on with the next. After the third failure in a row, the integration shows it, and it's due again only after a new event or the next comparison |
| `reading` | The forge refuses the credentials | `locked-out` | Nothing more, because the port [has marked](../../integration-service/calls.md#errors) the connection or the installation |
| `storing` | afakt has the change | `waiting` | Takes the entry off the list, unless a new event has raised its [generation](../../integration-service/intake.md#the-services-own-tables) during the read |
| `storing` | It belongs to a record that afakt doesn't have yet, such as the issue of a comment | `waiting` | Puts that one on the list, and notes in this entry that it waits for it. This entry isn't due before afakt has the other record |
| `storing` | The forge no longer has the record | `waiting` | Marks the record as gone, if afakt has one. The entry goes, and so do those that wait for it |
| `locked-out` | The port has removed the mark, with or without new credentials, and the integration service has woken the workflow | `waiting` | Goes on with the list |
| Any | Somebody removed the integration | The end | Finishes its entry |

**A renewed entry stays.** Suppose that somebody pushes while afakt reads the pull. The event for that push raises the entry's [generation](../../integration-service/intake.md#the-services-own-tables), so Read gets the pull once more and doesn't miss the last change.

## Order and share

The entries that work waits for come first. A pull and everything on it lead the list. Branches follow, then issues, and comments come last. Among equals, the oldest leads.

**Reads after events have a [share of the calls](../../../github-webhooks/receiving.md#calls-to-github),** since strangers can cause them. When it's used up, these entries wait for the next hour. Entries from the comparison don't count toward the share. If the comparison finds a record that's already waiting, the entry no longer counts either. Nobody outside can then hold a change back beyond the next comparison. The [limiter](../../integration-service/calls.md#the-limiter) also holds back reads after events while less than a quarter of the hour's calls remains.

**Only the more important kinds go onto a long list.** Above 1,000 entries, the integration service leaves out events about issues and comments, and counts them. The comparison finds those changes later.

## Open questions

1. **Does a dismissed refusal still hold up a pull?** The proposal is yes. Otherwise, everybody with write access could remove findings without a reviewer. The person who wrote them, or the operator, can approve instead.
2. **Does afakt take back an answer that somebody else has edited later?** The proposal is no. It keeps the text that the person wrote, and shows the edit.
