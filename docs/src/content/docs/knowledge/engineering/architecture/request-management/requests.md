---
type: Architecture
title: Requests
description: The parts of a request, its kinds, and how it ends. Covers when something is a request and when it isn't, waiting, the records that a request can lead to, and permission.
x-afakt-id: 01mb287hwzfdy8wgyrqk299znn
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:16:00Z"
tags: [afakt, request-management, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Requests

A **request** is something that somebody asks somebody else to provide, decide, or do. It belongs to one [project](../project-management/index.md).

This page is a proposal, except for the [settled points](index.md#settled-points).

## When it's a request

An ask that doesn't belong to a record is a request. These cases aren't:

| Ask | Record |
| --- | --- |
| A record needs a decision or a fact, such as the choice between two names in a pull | A [question](../work-management/questions.md) on that record |
| A person with access says what the project should deliver | A [work item](../work-management/work-items.md), with what they said as its [origin](../work-management/origins.md) |
| A person asks for a build | A [build](../work-management/workflows/build/index.md), which can have a work item |
| An agent needs work from another agent, and can say what | A work item or a [change](../change-management/changes.md) |
| A condition that has an [alarm](../alarms/index.md), such as an expired sign-in | The alarm, and the incident if it has one |

An ask for access, or for a step that only a person can take, is a request even when a work item waits for it.

A person with access can file a request too, when they want an answer or something that may not turn out to be work. They do that in the web UI or with a command, because their issues become work items. afakt never asks for one before somebody writes a work item.

## Parts of a request

| Part | Meaning | Number |
| --- | --- | --- |
| Title and text | What the requester asks, in their own words, with their reason | 1 |
| [Kind](#kinds) | What sort of thing they ask for | 1, or none until somebody has accepted a stranger's |
| Requester | The person, agent, program, or outside account that asked | 1, or more after [duplicates](handling.md#duplicates) |
| [Handler](handling.md#who-handles-it) | Who has to answer now | 0 or 1 |
| [State](#states-and-endings) | `Open` or `Closed` | 1 |
| Missing | What the handler still needs from the requester | 0 or 1 |
| Needed by | A date that the requester gave | 0 or 1 |
| Reply | What the requester gets back, in words | 0 or 1 |
| Led to | The work items, changes, pulls, and incidents that came out of it | Any |
| Waiting work | The records that stop until it's closed | Any, and often none |
| Acceptance | For text from outside: who accepted which version, and when | 0 or 1 |

A request also has the [parts of every record](../work-management/index.md#parts-of-every-record), such as its source and history. It can name products and systems that it's about, so that each shows its open requests.

**Only the requester writes the text.** A handler that has to sharpen it puts that into the work item, change, or pull. A new version of the text comes only from the requester.

## Kinds

| Kind | Asks for | It has to say | Fulfilled when |
| --- | --- | --- | --- |
| `Information` | A fact or an explanation that's not yet part of any record | The question, and what the answer is for | The requester has a reply |
| `Access` | A right, a tool, or a credential that the requester lacks | What, for which work, and why | Somebody has set it up, and the reply says how to use it |
| `Action` | Something that only a person can do, outside afakt | The step to take, and by when | The person says that it's done |
| `Work` | Something built or fixed | What's wrong or missing | The work that it led to is over, and the requester has what they asked for |
| `Configuration` | Another setting or policy of the factory | The setting, the new value, and the reason | The change or the pull for the new value is over |

An example of `Configuration` is work on improvement that finds a better value for a setting or a policy of the factory. It files the request, which leads to a [change](../change-management/changes.md). Where that sort of change has a [routine procedure](../change-management/permission.md#routine-procedures), the change runs from it. Another example is a [loop that could start more alone](../work-management/origins.md#rights-of-a-loop).

A project doesn't add kinds of its own. The kind only has to say who handles a request and what it needs.

## States and endings

Its state is `Open` or `Closed`. Closing it records an ending, along with who gave it and why:

| Ending | Meaning |
| --- | --- |
| `Fulfilled` | The requester got what they asked for |
| `Declined` | Somebody decided not to do it |
| `Withdrawn` | The requester doesn't want it any more |
| `Duplicate` | Another request asks the same, and has a link |
| `Expired` | It waited for its requester, who didn't answer after a notice |

- **A request doesn't close by itself** while it waits for its handler or for work.
- **A closed request can open again,** by its requester or by anybody who may work in the project. It keeps its history.
- **The requester hears about the ending,** with the reason.
- **A request that led to work closes when the work does.** For work that ends without a result, such as a dropped item, the handler chooses both the reply and the ending.

## Waiting

A request waits like other records, and [says for whom](../work-management/waiting.md):

| It waits for | Who has to act | Limit |
| --- | --- | --- |
| A person to accept a stranger's text | A person with access | 7 days, or 1 day for a report about a release |
| Its handler | The handler | 1 day |
| What's missing | The requester | 7 days, and then the notice |
| A [question](../work-management/questions.md) on the request | The operator | 1 day |
| The records that it led to | Whoever each of them waits for | None |

The limits are first guesses. A request past its limit reaches people in the [same way as any late wait](../work-management/waiting.md#when-something-takes-too-long).

**Work can wait for a request.** A record that waits for one doesn't get a new launch unless it can go on another way. When the request closes, the work wakes, and whoever goes on reads the reply and the ending. A `Declined` request also unblocks the work.

**Waits never form a circle.** A request that led to a work item can't also hold it up, and afakt refuses the link that would do that.

## What it can lead to

| Record | When |
| --- | --- |
| A [work item](../work-management/work-items.md) | The answer is a result to deliver |
| A [change](../change-management/changes.md) | Something outside a repository has to be different |
| A [pull](../work-management/pulls.md) | A file has to change, and there's nothing that a work item would add |
| An [incident](../incident-management/incidents.md) | A product fails its users, after [an agent has seen the effect](../incident-management/response.md#reports-from-strangers) |
| None | The answer is a reply |

**No work item, change, or pull exists for a stranger's request before somebody has accepted it.**

## Permission

A request permits nothing, whoever files it.

- **A work item from a request has the origin behind the request.** An item from a loop's request has the loop as its [origin](../work-management/origins.md), and needs the same yes. Asking isn't a way around it.
- **The yes belongs to the work item, change, or pull,** and not to the request. A [change](../change-management/permission.md) that needs one gets it through its own question. Closing a request as `Fulfilled` permits nothing.
- **The requester never judges the result of their own request** where a review or a verdict applies.
- **A handler acts with its own rights.** A request from somebody with more rights doesn't lend them.

## Comments and questions

People and agents can comment on a request. A comment [doesn't decide anything](../work-management/index.md#parts-of-every-record). When the handler needs something from the requester, it sets **Missing**, and clears it after the answer. One that needs a decision from the operator asks a [question](../work-management/questions.md) on the request.
