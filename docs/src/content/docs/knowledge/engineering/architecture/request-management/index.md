---
type: Index
title: Request management
description: How somebody asks for something that isn't about a record yet, such as a report from a stranger or an agent that needs more access. For people and agents who build afakt.
status: draft
updated: "2026-12-29"
tags: [afakt, request-management, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Request management

A **request** asks somebody to provide, decide, or do something. It's a record of its own, from the moment somebody asks until they have an answer. People file requests. Agents and afakt do too, and a stranger's issue in a public tracker arrives as one.

These pages are a planned design, and nobody has built any of it yet. Everything here is a proposal, except for the [settled points](#settled-points).

## Requests and other records

What sets a request apart is where it sits. Each [question](../work-management/questions.md) belongs to a record, such as a work item or a pull. A request doesn't belong to another record.

| Record | What it says | Where it sits | Ends when |
| --- | --- | --- | --- |
| Request | Somebody asks for something | On its own, in a project | The requester has an outcome |
| [Question](../work-management/questions.md) | A record needs a decision or a fact | On that record | It has an answer, or nobody needs one |
| [Work item](../work-management/work-items.md) | The project should deliver a result | On its own, or below a goal | Its criteria hold |
| [Change](../change-management/changes.md) | Something outside a repository has to be different | On its own | An attempt succeeds |
| [Incident](../incident-management/incidents.md) | A product fails its users | On its own | Checks show that it works again |

**The ask and the work are separate records.** A request says who wants what, and whether they got it. A work item, a change, or a pull says how somebody does it. One request can lead to more than one of these, and two requests can lead to the same one.

## The model in one picture

![A requester, who is a person, an agent, afakt, or a stranger, files requests, and one handler at a time works on each. An issue in a public tracker can stand for a request. A request can lead to work items, changes, pulls, and incidents. Work can wait for a request, and a question can be about one. Issues, work items, changes, pulls, incidents, questions, and waiting work have dashed lines, because other pages describe them.](./model.d2)

- **[Requests](requests.md)** covers the record, from its kinds to what it can lead to.
- **[Filing and handling](handling.md)** has who can ask, what happens to a stranger's issue, and who answers.
- **[Faults and alarms](faults.md)** has what can go wrong.

## An example

While it builds a feature, an agent finds that it has to read a second repository, and it can't.

1. It files a request of the kind `Access`, with the repository, the work item, and the reason. Work on the item waits.
2. Only the operator can grant that. The request is in their [list](../work-management/waiting.md#the-list-for-one-person).
3. They add the repository to the project and close the request as `Fulfilled`, with a reply that says so.
4. Because an agent's rights [never widen](../agents/identity.md#rights-fixed-at-creation), the next launch gets a new agent. That one has the access, and reads the reply.

What if they refuse? The request says why, and work goes on. An agent for that item then has to find another way to build the feature. If there's none, the item gets a [question](../work-management/questions.md) about what to leave out.

## Permission

A request permits nothing. Whatever comes out of it needs the same reviews, verdicts, and yes as if nobody had asked. The record for the work settles who may decide, as for a [change that's reserved](../change-management/permission.md#who-decides) for the operator.

## Outside service management

The term and the model come from IT service management, where a service request is separate from an incident. City service trackers and the proposal processes of open source projects share one trait with it. The ask has its own record and ending, apart from the work.

afakt differs in two places. A request never grants authority, and it covers requests for information too.

## afakt's own requirements

These drafts have the promises that matter most:

- [A stranger's issue arrives as a request](../../../../../../requirements/server/work-service/stranger-issue-is-a-request.yaml)
- [Agents don't get a stranger's text before a person accepts it](../../../../../../requirements/server/work-service/text-from-strangers.yaml)
- [A request grants nobody a right](../../../../../../requirements/server/work-service/request-gives-no-right.yaml)
- [A request can't time out while it waits for its handler](../../../../../../requirements/server/work-service/request-stays-open.yaml)
- [Whoever asked hears how it ended](../../../../../../requirements/server/work-service/request-ending-is-told.yaml)
- [The same filing makes one request](../../../../../../requirements/server/work-service/request-filed-once.yaml)

## Settled points

- A request is a first-class record of its own.
- Each question belongs to one record, such as a work item or a pull.
- An agent, afakt, or somebody else can respond to a request, and not only the operator.
- A stranger's issue arrives as a request, and becomes a work item only once somebody accepts it.

## Open questions

1. **Does accepting a stranger's request also say yes to the work?** The proposal is yes. The person has read the text and judged that the project can act on it. The work item then needs a review like any other, and no second yes.
2. **May an agent write the reply that a stranger reads?** The proposal is that an agent drafts it and a person with access sends it. The agent knows private facts about the project, and anybody can read the reply.
3. **May an agent decline what a person asked for?** The proposal is no. It can say why it would, and pass the request to a person.
4. **May a request expire?** The proposal is only while it waits for its requester, and after a notice. A request that waits for its handler never does.

## Names

- **Request** means this record. A [pull request](../work-management/pulls.md) is GitHub's name for what stands for a pull. Asking afakt directly for a build or a review doesn't file a request.
- **Requester** is whoever filed it, and **handler** is whoever answers it.
- **Accept** means that a person read a stranger's text and let agents have it.
