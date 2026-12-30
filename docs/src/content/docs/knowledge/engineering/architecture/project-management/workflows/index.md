---
type: Index
title: Workflows of project management
description: How Temporal workflows keep afakt's records and a forge in step, who starts which workflow, and what works without one.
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
| [Read](read/index.md) | The outside records of one integration that afakt has to read | Somebody removes the integration |
| [Comparison](compare/index.md) | The regular comparison of one integration with its forge | The same |
| [Write](write/index.md) | The changes that wait for one integration | The same |

**Each integration has one of each, and not one for each record.** The credentials belong to the forge connection and the installation, and the limits and an outage to the installation. GitHub also asks its clients to [send one request after the other](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api). The [limiter](../integration-service/calls.md#the-limiter) keeps to that across the workflows of all integrations that use one installation.

No agent works in any of them, so none creates one. They only bring in what others have written, and the workflows of [work management](../../work-management/workflows/index.md) decide what follows.

These pages have the rest:

- [Common rules](common-rules.md)
- [Common faults](faults.md)
- [Gaps in the model](gaps.md)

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

The [shared rules](../../work-management/workflows/common-rules.md#how-they-work) of the workflows in work management hold here too. In this area, they mean:

- **`wake` is the only signal,** and it also starts a missing workflow. The integration service sends it after each new entry, after a change to the integration, and when the port removes a mark of refused credentials.
- **Every five minutes, the integration service wakes all three** for each integration, like the look at everything open. A workflow that has nothing to do goes on waiting.
- **The ID contains the ID of the integration,** as in `read/INTEGRATION`. Temporal then refuses a second one.
- **The records decide.** On each wake, a workflow reads its list and the integration, and nothing in its memory counts more than that.

They run on the Temporal worker in the server. Now and then, each one starts over with an empty history, between two entries.

## Integrations that aren't forges

The [target](../../change-management/environments.md#targets) of a change can be an environment behind Argo CD, for example. That takes an integration too, but not the port for forges. afakt starts with GitHub alone, so this part comes with the first integration of that kind (proposed):

| What happens | What this side does |
| --- | --- |
| A change workflow reads a target, or an attempt does something there, such as a step, its check, or the end of a step after a stop | The adapter makes the call for that workflow at once. Write and its list have no part in it, because an attempt has to know the result before its next step |
| Somebody has to know what a step does, and who may allow it | The adapter has a list of its operations. For each one, it says what change management needs to decide that. An operation that isn't on the list is up to the operator |
| A target reports something, or a comparison finds it different | Read stores what's there now |
| A `running` attempt has that target | The work service wakes the attempt, which judges it with its own check. Read doesn't write a change |
| No `running` attempt has it, and none has left it like that | Read writes a change that's [already `done`](../../change-management/changes.md#changes-from-outside), in the same transaction. It starts nothing. A target that a `halfway` attempt still has is no exception, because that attempt has ended and can't run a check. If a stop ended it, and an outside system finishes its step only afterward, the change names that attempt |

- **Such an integration has Read and the comparison.** It has a Write workflow only if records of afakt's sync there. In the comparison, a target takes the place of a repository, and doesn't need a cursor, because afakt always reads the whole state.
- **The rules for calls are the same as at a forge.** An adapter never waits for a limit or an outage, and a refusal of the credentials counts for every caller.
- **Safe mode is up to whoever calls.** An attempt asks before each step, as Write does before each call.

## What works without a workflow

- **Projects and products.** To create or change one is a write to afakt's database, in the request of whoever does it. It doesn't have to wait for anybody, and a restart can't leave it half done.
- **Adding or removing an integration or a repository.** That's a write as well. The wake after it has the comparison bring in a new repository.
- **Taking in an event.** [Intake](../integration-service/intake.md), in the integration service, reads it from NATS and finds the repository and with it the project. Then it adds an entry to the list to read, and only after that confirms the event. If the server ends before the last step, NATS [sends the event again](../../events/delivery.md#readers-that-were-away). [GitHub webhooks](../../github-webhooks/index.md) has the way up to there.
- **Judging an edit.** Whether a person may do something in afakt is a check of the work service, in the same transaction as the change.

## Open questions

1. **Does Write hold everything back in safe mode?** The proposal is yes. Nobody can take back what a public place has shown, and afakt's records may be wrong at that moment. During that time, a question doesn't become an issue, but the operator still finds it in afakt.
2. **Is one read at a time fast enough?** At a guess of 200 milliseconds for each, that makes 300 in a minute, which is the most that [the share for webhooks](../../github-webhooks/receiving.md#calls-to-github) allows anyway. Only use can show whether it's enough.
