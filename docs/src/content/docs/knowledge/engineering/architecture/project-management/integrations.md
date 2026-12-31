---
type: Architecture
title: Integrations
description: How a project works with outside systems such as forges and issue trackers. Covers what afakt syncs, which side has the last word, external records, events, and people without access.
x-afakt-id: 01maxftyp1fz7tefwa34hpp9gq
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T04:51:00Z"
tags: [afakt, project-management, integrations, architecture]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Integrations

An **integration** connects a project to one outside system, such as a forge or an issue tracker. afakt can send records there and get events back. Its own database always has the whole model, so no other part of afakt has to know which outside systems a project uses.

A project can have any number of integrations. Its code can be in two forges while its issues are in a tracker from somebody else.

The model allows that, and afakt starts with GitHub alone. Except for these points, this page is a proposal.

In the server, the [integration service](integration-service/index.md) does this work. Pages below it cover intake, the calls to a forge, and the order of work.

## Parts of an integration

| Part | Meaning | Number |
| --- | --- | --- |
| Outside system | Its kind and its address. For a forge, both come from the connection's provider | 1 |
| Scope | What it covers there, such as a repository or a team. On a forge, that's at first only the repositories that the operator added. A whole organization could include one of another project | Any |
| Credentials | The [secrets](../secrets/index.md) for calls, and for checking events. For a forge, the provider has them | Any |
| Accounts | The outside accounts that wrote something there, each with the forge's number for it and its name. A setting says which ones are the operator's. Once people sign in, afakt can link an account to a person | Any |
| Synced records | A row for each kind of record, as in the next section | 1 or more |
| Removed | A mark with the time when somebody [removed it](#open-questions) | 0 or 1 |

One GitHub App can cover the repositories of all projects, so it isn't part of an integration. The server keeps these records for it:

| Record | Parts |
| --- | --- |
| Forge provider | The forge's kind and address, an external ID, and the names of two secrets. The external ID is the forge's ID for the program that afakt acts as there, such as the ID of a GitHub App. The first secret has the type [`github-app`](../../../rfcs/0009-credential-brokering/rules.md#secret-types), which holds the App's ID and key. The second is the [webhook secret](../github-webhooks/index.md#app-and-secret). That way, afakt stores the key and the webhook secret only once. It also has the mark of a [refused key](integration-service/calls.md#errors) |
| Connection | Its provider, its ID on the forge, the account that it's for, and its limits for calls, because GitHub [counts them for each installation](../../../../../../constraints/github-call-limit.yaml). It also has the mark of a [refusal](integration-service/calls.md#errors) |

**A provider is unique by its address and external ID together.** So a server can have two GitHub Apps at one address, such as one for each of two accounts. One address still has only one kind of forge.

**The provider and its `github-app` secret both have the App's ID.** With it on the provider, afakt can tell two providers apart without reading a secret. The two have to agree, but nothing checks that yet.

afakt starts with one provider. The integration refers to one connection, so a project with repositories in two accounts has two integrations.

## What afakt syncs

For each kind of record, the integration says which way it goes and which side has the last word. Here's a project with three of them:

| Integration | Records | Direction | Last word |
| --- | --- | --- | --- |
| GitHub | Repositories, pulls, merges, and checks | Both | GitHub |
| GitHub | Reviews of pulls, with their verdicts. afakt's own go there as [checks](../work-management/reviews.md#verdicts) | Both | The side where somebody gave the verdict |
| GitHub | Questions as issues, and answers as comments there | Both | afakt |
| A second forge | Repositories, pulls, merges, and checks | Both | That forge |
| An issue tracker | Work items | Both | afakt |
| A package registry or a store | [Publications](../release-management/publishing.md#publications) | Both | The registry or the store, on what it has |
| An incident tool | [Incidents](../incident-management/incidents.md) | Both | afakt |

**For each record, one side has the last word,** for all the parts that sync. If two sides shared a record, each decision would need an answer from both. Some parts exist only in afakt, such as the launch behind a head, or the verdicts that allowed a merge. Those don't sync.

**For work items and questions, that's always afakt.** A tracker doesn't know the criteria or the verifications, so it can't say that something is `Done`.

## External records

An **external record** is what stands for a record of afakt in an outside system. For a work item, that can be an issue. For a pull, it's the pull request, and there the outside one came first. afakt keeps a link to each:

| Part of the link | Meaning |
| --- | --- |
| Integration | Which outside system it's in |
| External ID and address | Where to find it there |
| Versions | The last version that afakt has seen on each side |
| Gone | Whether somebody deleted it there, or removed the integration |

A record has at most one external record in each integration, and none of them stands for two records. They can come and go. When both sides change at once, afakt keeps the change from the side with the last word. The [source](../work-management/index.md#parts-of-every-record) of a record never changes, even after somebody deletes the original.

## Events from outside

1. The receiver checks that the message is real, and publishes an event for the integration to read. The same one can come twice.
2. Then it reads the record in the outside system, and the history there. The event only shows where to look, because their order can be wrong, and GitHub [sends each one only once](../../../../../../constraints/github-webhook-sent-once.yaml).
3. If the record is different there, afakt changes its own.
4. That change starts whatever comes next in afakt, as if somebody had made it here.
5. From time to time, the integration compares both sides to find what the events missed. It keeps the time of the last comparison that succeeded, so that a screen can show how old a copy is.

Take a review that somebody writes on GitHub. It becomes a [review with a verdict](../work-management/reviews.md) in afakt, and the workflow for the pull goes on from there. That workflow does the same after a verdict from an agent, or by a person in afakt's own UI. It never sees GitHub's event.

afakt recognizes its own changes when they come back as events, and doesn't send them out again.

**afakt's own changes take the other way.** After a [change event](../events/index.md) for a record that syncs, the integration compares the record with the last version that it sent. It puts the difference on its list of changes to send. If an event got lost, the regular comparison finds the difference.

The [workflows](workflows/index.md) of this area do these steps, and say who starts what.

An event goes to the project whose integration has it in its scope. On a forge, that's a repository, and in an issue tracker, it can be a team. If no scope covers the event, the integration service only counts it. [Intake](integration-service/intake.md) says how an event from a forge becomes an entry on the list to read.

## Edits from outside

**An edit from outside doesn't get extra rights.** When afakt has the last word, it treats the edit as a request. It makes the change only if the same person may do that in afakt. If not, the outside system gets the old version back.

**Merges are different.** The forge has the last word, so afakt [records them](../work-management/pulls.md#merges).

**Closing an issue is a request too.** The work item becomes `Done` only if it meets [the conditions](../work-management/work-items.md#conditions-for-done), and otherwise the issue opens again, with a comment that says what's missing. When somebody closes it as not planned, afakt drops the item with that reason, unless it still has an open child, pull, or change. In that case, the issue opens again too.

**People without access can still report something.** In a public repository, anybody can open an issue. A stranger's arrives as a request, and becomes a work item only once somebody with access accepts it. Its text then becomes the description. The [intent](../work-management/work-items.md#intent) is still missing, because a stranger can't start any work. Whoever accepts it writes one, or adopts the text. Agents don't get the text before that, because it could try to give them orders. Comments, reviews, and pulls by strangers wait in the same way. Once somebody has accepted the issue, afakt reverts a stranger's changes to it like any other edit without permission.

## Outages

Work in afakt goes on without the outside system. Changes for it wait until it's back. Only steps that need its last word stop, such as a merge.

Once it answers again, the integration brings in what happened in the meantime, including earlier attempts to merge. If the outside system no longer has a part of it, the record in afakt says that it's unknown.

The [faults](../work-management/faults.md#integration-service) of an integration have a list of their own.

## Open questions

1. **Can two projects share an integration?** The proposal is no, because every part belongs to one project. Their integrations can refer to the same connection.
2. **What if somebody removes an integration?** The proposal is that the row stays and gets the mark `removed`, so a repository always has an integration. afakt marks its external records as gone. Pulls keep their last state, and their workflows end.
3. **Is chat an integration too?** A question could go there, and the answer could come back as an event.
