---
type: Architecture
title: What work waits for
description: Everything that can hold up work items, pulls, changes, and releases, with a limit for each and the person or program that has to act. Covers pauses, the list for one person, and how the operator hears about long waits.
x-afakt-id: 01may3vqghew29qxnjkvjeyzn9
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T10:45:00Z"
tags: [afakt, work-management, architecture]
sidebar: {order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# What work waits for

For each open [work item](work-items.md), [pull](pulls.md), [change](../change-management/changes.md), [release](../release-management/releases.md), [incident](../incident-management/incidents.md), [problem](../problem-management/problems.md), and [request](../request-management/requests.md), afakt answers one question: who or what does it wait for, why, and since when? There can be two or more answers at once, and it shows them all. The server works this out in one place, so screens, commands, and notifications all agree.

**After a change to any record, the server works out again what waits for it.** Examples are a pull with that blocker, and everything below an item whose pause has ended. The [event](../events/index.md) is only about the record that changed. For limits and dates, the server has timers. Every five minutes, it also goes through everything that's open, in case it missed something.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Kinds of wait

| It waits for | Who has to act | The clock starts when | Limit |
| --- | --- | --- | --- |
| The answer to a [question](questions.md) | The person it's addressed to | The agent asks | 1 day |
| Somebody to accept a [stranger's text](../project-management/integrations.md#edits-from-outside) | A person with access | It arrives | 7 days, or 1 day for a report about a release |
| A yes to work from [some origins](origins.md#rights-of-each-origin) | The operator | Another agent has approved the item | 7 days |
| The operator, for an [incident](../incident-management/workflows/incident/operator.md) that they have | The operator | The incident goes to them | 1 day |
| A [verdict](reviews.md#verdicts) | A reviewer | The version is there | 1 hour, or 1 day for a person |
| A [check](reviews.md#checks) | The system that runs it | The version is there | 1 hour |
| A fix | The author if that's a person, or else an agent | A reviewer requests changes, a check or a merge fails, or a conflict appears | 1 hour, or 1 day for a person |
| The end of a draft | The author if that's a person, or else an agent | The pull becomes a `Draft` | 7 days |
| A running [launch](agents.md) | The agent | The launch starts | The launch's own time limit |
| A free computer | afakt | The launch could start | 1 hour |
| Another work item | Whoever that one waits for | Somebody adds the blocker, or the other one opens again | None |
| Another pull | Whoever that one waits for | Somebody adds the blocker | None |
| A [change](../change-management/changes.md) | Whoever that one waits for | Somebody writes it, or adds it as a blocker | None |
| A [request](../request-management/requests.md#waiting) | Whoever that one waits for | Somebody adds it as a blocker | None |
| A [target](../change-management/environments.md#changes-to-the-same-target) that another attempt has | Whoever works on that attempt | The change or the pull could start | 1 hour |
| The end of a [hold](../change-management/environments.md#holds) | Whoever has to meet its condition, or else its author | The hold starts | 1 day |
| A condition of a [channel](../release-management/publishing.md#channels) | afakt, or the person whose yes it needs | The release is ready for it | The condition's own time, or 1 day for a person |
| A target branch that [fails a check](reviews.md#checks) | Whoever works on its `Defect` | The check fails again | 1 hour |
| The build of a [release](../release-management/releases.md#states) | The system that runs it | The build starts | 1 hour |
| A [release with an item's result](../release-management/releases.md#work-items-and-releases), if a criterion is about that | Whoever that one waits for, or whoever can request one | The item's pulls have merged | None. If the product [releases only on request](../release-management/releases.md#start), 1 day while no release with them is open |
| The [merge queue](pulls.md#merges) | The forge | The pull enters the queue | 1 hour |
| An outside system that's down | Its owner | The first call fails | 1 hour |
| The end of a [fault](/knowledge/engineering/faults/) in afakt | Whoever has its alarm, or else afakt | The fault starts | 1 hour |
| The end of a [pause](#pauses) | Whoever paused it | The pause starts | 7 days |
| A reason to [look into a problem](../problem-management/problems.md#when-somebody-looks-into-it) | Nobody, until there's another case | The newest case arrives | 90 days |
| Nothing | afakt, with the next step | The last wait ends | 10 minutes |

The limits are first guesses. Real numbers have to come from use. Waits for other work have none, because the other one has its own.

**An agent at work is a wait too.** Without that row, an item that an agent works on would look like one that nobody has started.

**A review can lose its reviewer.** If a person takes one and doesn't judge within the limit, an agent can take it over.

**After a failed launch, the next one can start.** The item shows each failure. After the third in a row, afakt doesn't start another one of [the same kind](agents.md#kinds-of-work), because that would probably fail as well. It [asks the operator](questions.md), and after the answer, the count starts again.

**A failure that a known fault explains doesn't count** (proposed). An example is a launch that ends because its provider is down. The fault has to be active for something that the launch needs, and its page has to name this effect. The work then waits for the end of the fault, and goes on without a question. Otherwise, one outage would lead to a question about each piece of work.

**One wait leads.** Some places have room for only one. Screens and commands all show the same one there. A pause always leads. Without one, it's the wait that the reader can end, or else the one whose limit comes first. A wait without a limit comes last, and between equals, the older one leads.

**Other activity doesn't restart a clock.** A comment on a pull doesn't make its review any newer. A new head does, because it's a new version.

## Pauses

Somebody can pause a work item or a pull, with a reason. That's also possible for a change, a problem, and an incident. A pause on an item also covers everything below it. It covers a pull that has items if it covers each of them. For a pull without one, somebody pauses the pull itself.

- **No new launch starts, and no attempt of a change.** What runs already can finish. An attempt goes on together with [its pulls](workflows/pull/index.md#pulls-of-an-attempt), and so do their reviews and merges.
- **No merge starts.** afakt also takes a queued pull out of the merge queue, and that merge ends as [`Withdrawn`](pulls.md#merges). After the pause, afakt asks for a new one if the pull still meets the conditions.
- **Verdicts, checks, and answers still arrive.** They count after the pause as they would have before.
- **Some clocks stand still.** Launches, fixes, and merges can't go on during a pause, so the time doesn't count for them.

**Taking a pull out of the merge queue by hand also pauses it,** in the name of whoever did that. Otherwise, afakt would put it straight back.

**Cancelling a task or interrupting a conversation also pauses the work behind it,** in the name of whoever did so. This also applies while the launch waits for a worker. For a review of a pull, afakt pauses the pull. A [build without a work item](workflows/build/index.md#a-build-without-a-work-item) ends instead, because nothing would start another one. Without the pause, afakt would start the next launch within minutes. A stopped launch doesn't count as a failed one. When afakt ends a launch by itself, the work goes on without a pause. There's none after a stop of everything either, because [safe mode](../fdir/responses.md#safe-mode) already keeps the next launches and merges from starting. When the operator ends it, afakt first lists what the stop has ended. They choose what stays paused, and the rest goes on.

**Only the operator can end a pause of their own.**

**An agent never ends the pause of another agent.** Otherwise, one that did damage could start itself again. A pause from [containment](../change-management/permission.md#containment) ends with its incident, or when the operator says so. Whoever set any other pause can end it, and so can a person who may work in the project.

## The list for one person

One list shows a person everything that waits for them, across projects:

- incidents and alarms that an agent has handed over to them, and those that only they can close,
- questions that they have to answer, with the [sign-offs](questions.md#sign-offs) among them,
- text from strangers that somebody has to accept,
- [requests](../request-management/requests.md) that they handle, or that ask them for something that's missing,
- improvements and other work that needs their yes,
- reviews that wait for their verdict,
- fixes and drafts of their own pulls,
- their own pauses that are past the limit.

An alarm that belongs to an incident isn't there twice. Incidents and alarms come first, with the level `now` at the top.

Below them, the one whose limit comes first is at the top, until there's a decision about [the order of work](work-items.md#open-questions). A question that holds up work since yesterday then comes before an issue that still has four days. Each entry says which work it holds up.

## When something takes too long

After the limit, afakt tells somebody. It uses the levels of an [alarm](../alarms/index.md#levels), and doesn't need a new kind of record.

| Level | When |
| --- | --- |
| `now` | Never. Work that waits isn't an emergency |
| `today` | A wait is past its limit, and an agent couldn't end it |
| Summary | A wait was past its limit, and is over |

**Waits with the same cause send one message.** During an outage of the forge, for example, it says that the forge is down, and gives the number of pulls that wait for it.

For a wait that only a person can end, there's no agent to try first. The entry in their list turns late, and the message for the day includes it.
