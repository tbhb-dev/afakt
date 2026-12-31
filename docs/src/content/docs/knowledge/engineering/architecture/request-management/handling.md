---
type: Architecture
title: Filing and handling
description: Who can file a request and who answers it, with the rules for strangers and for duplicates. Covers acceptance, replies on a public tracker, and the work for agents.
x-afakt-id: 01mb287jfzeb18rxba64k2r4h8
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:16:00Z"
tags: [afakt, request-management, architecture]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Filing and handling

This page says how a [request](requests.md) gets in, and who answers it. It's a proposal, except for the [settled points](index.md#settled-points).

## Who can file

| Requester | How | What happens first |
| --- | --- | --- |
| A person with access | The web UI or a command | The request gets a handler |
| An agent | A tool of its launch | The request gets a handler. Every kind of work can file |
| afakt | A program that hits a limit or gets to a fixed point | The request gets a handler |
| A stranger | An issue in a public repository | A person [accepts it](#strangers) |

Somebody who files a request says its kind, except for strangers. An issue that a person with access opens doesn't file one. It becomes a [work item](../project-management/workflows/read/storing.md).

## Strangers

In a public repository, anybody can open an issue. It becomes a request, and not a work item.

**Its text is data until a person accepts it,** and never an instruction. Agents get neither the title nor the text, because either could try to give them orders. Nor do they get a summary of it. A list shows that a stranger's request is there, and since when. The issue is the request's [external record](../project-management/integrations.md#external-records) and stays with it, also after acceptance and after any work comes out of it.

A person with access reads it and does one of these:

| Choice | Result |
| --- | --- |
| Accept | Agents may read this version. The request gets a kind and a handler |
| Decline | The request closes with the reason. Agents never get the text |
| Duplicate | The request closes with a link to the other one |

**A person accepts the version that they saw.** If the stranger has edited the issue since, afakt refuses the acceptance and shows the new text. Otherwise, somebody could put orders for an agent into it right before the click.

**Before acceptance, the stranger can edit and close the issue,** and afakt follows. Closing it closes the request as `Withdrawn`. After acceptance, an edit goes back, as for [other edits from outside](../project-management/integrations.md#edits-from-outside), but closing it still withdraws. Before or after acceptance, a close by a person with access declines the request. When that person or the stranger opens the issue again, the request opens again. Records that the request led to stay, and follow their own rules.

**Accepting a request doesn't accept its comments.** A person has to accept each comment from a stranger separately before an agent may read it, also for comments that arrive after the request has a handler.

**A work item that the request leads to gets an issue of its own** if the project keeps work items as issues. No external record stands for two records, so afakt links the two issues.

### Replies to a stranger

afakt tells the requester about acceptance and about the ending with fixed words and the link to the record. A reply in free words goes out only after a person with access has read it. afakt then posts it on the issue and closes the issue. If the forge refuses it, afakt [doesn't try again by itself](../project-management/workflows/write/index.md#moves), and a person with access sends it again.

## Duplicates

Before a request reaches its handler, afakt compares it with open and closed requests about the same thing. A program compares titles, and an agent can compare meaning, but only for text that it may read.

**A duplicate keeps its requester.** It closes as `Duplicate` with a link, and the other request adds its requester. Each of them hears how that one ends. If it has ended already, the new requester hears that at once.

The same filing can also arrive twice, such as after a repeated event. [One request](../../../../../../requirements/server/work-service/request-filed-once.yaml) comes of it.

## Who handles it

A request has one handler at a time. Agents, programs, and people with access can all take that place.

| Kind | Handler at first |
| --- | --- |
| `Information` | An agent |
| `Access` | The operator |
| `Action` | The person who can do it, or else the operator |
| `Work` | An agent |
| `Configuration` | An agent, or the operator for a [reserved change](../change-management/permission.md#who-decides) |

**A handler can pass a request on,** with a reason. Who had it and when stays in the [history](../work-management/history.md).

**A handler looks for an existing answer first,** such as an earlier request, a work item, or a page of the [knowledge base](../project-management/products.md#knowledge-bases).

**An agent can't decline what a person asked for.** It says why it would and passes the request to a person. Other endings are open to it, such as `Fulfilled` or `Duplicate`.

## Work for agents

`Fulfill` is a new [kind of work](../work-management/agents.md#kinds-of-work):

| Kind | Subject | Result |
| --- | --- | --- |
| `Fulfill` | An open request that the agent may read | A reply, an ending, or records that the request leads to |

It has no rights besides its own result. Like every kind, it can propose work items and ask questions, and it can request changes. It can't grant access, because that's never an agent's to give.

**The handler works on the request, and not on the work behind it.** Once the request leads to a work item, that one has its own agents. afakt wakes the handler when the work ends.

## Strangers at scale

A public tracker can get hundreds of issues at once. They cost no launches, because work waits for acceptance. But they can bury what a person has to see. The [list for one person](../work-management/waiting.md#the-list-for-one-person) can then show strangers' requests as one entry with a count. [Reads for them](../github-webhooks/receiving.md#calls-to-github) have a share of the calls.

## Open questions

1. **Does a request need its own workflow, or does the handler's launch carry it?** The proposal is a short workflow that wakes on each change and on each ending of the work behind it. Its pages come with the other workflows of this area.
2. **Can two projects share a request?** The proposal is no. A request belongs to one project, and a handler moves it if it went to the wrong one.
