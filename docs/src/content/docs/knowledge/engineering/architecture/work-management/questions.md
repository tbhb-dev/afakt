---
type: Architecture
title: Questions
description: How an agent gets an answer from a person, and what happens to the work in the meantime. Covers the parts of a question and an answer, the states, sign-offs, and questions as issues.
x-afakt-id: 01maxfqyktfwxa1tc7k687b4vv
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T04:50:00Z"
tags: [afakt, work-management, questions, architecture]
sidebar: {order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Questions

With a **question**, an agent gets a decision or a fact from a person. The **answer** is what the person says. A question is a record of its own and not a [work item](work-items.md), because an answer is enough to finish it. Plans, pulls, and criteria would have no use there.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Parts of a question

| Part | Meaning | Number |
| --- | --- | --- |
| Text | One question that makes sense without anything else | 1 |
| Recommendation | What the asker would do, and why | 1, or none if only the person can know |
| Choices | Answers to pick from. The person can always write their own | Any |
| Subject | What it's about, such as a goal, a plan, or a pull, each in the version that the asker saw | Any |
| Waiting work | The records that stop until there's an answer, such as a work item, a pull, or a [change](../change-management/changes.md) | Any, and often none |
| Asker | The [agent](agents.md) that asks, with the launch in which it does, or afakt itself | 1 |
| Addressee | The person who has to answer. For now, that's always the operator | 1 |
| [Answers](#answers) | What the person said | Any, and the newest counts |

## States

| State | Meaning |
| --- | --- |
| `Open` | Nobody has answered yet |
| `Answered` | It has an answer |
| `Withdrawn` | Nobody needs the answer any more, and the question says why |

## Answers

An answer is a record of its own, because it can come from somewhere else than the question, and more than one can follow.

| Part | Meaning | Number |
| --- | --- | --- |
| Text | What the person wrote or said | 1, or none if a choice says it all |
| Choice | The one that they picked | 0 or 1 |
| Author | The person who answered. Never an agent | 1 |
| Time | When they answered | 1 |
| [Source](index.md#parts-of-every-record) | Where they answered, such as in afakt or in a comment on GitHub | 1 |

**The newest answer counts.** People change their minds, and afakt keeps every answer. Work may have started from an earlier one by then, so everything that waited for it shows the change.

**An agent reads the answer and not a summary of it.** The agent that goes on with the work gets the question and the answer as the person gave it.

**The subject can change while a question is open.** If the asker is still at work, it checks whether the question makes sense, and withdraws it if not. An agent's launch has often ended by then. afakt then withdraws the question itself, and an agent asks again in the next launch if it has to. The same happens when everything that waits for the answer is over.

## While a question is open

Only the waiting work stops. For each part of it, afakt shows that it [waits for this person](waiting.md). An agent lists a record there only if it can't go on with its own recommendation and undo the work later.

A person finds their open questions in [one list](waiting.md#the-list-for-one-person), across projects. Before an agent asks, it looks for an earlier answer about the same subject.

## Sign-offs

A goal without a parent needs a [validation](requirements.md#validations) from a person. afakt asks for it with a question. The agent that looked at the evidence writes the recommendation, and the person's answer becomes the validation, with its text as the reason. If the person says no later, that's a new validation, and the goal opens again.

An agent that validates a goal further down can ask in the same way.

## Questions in a harness

A coding agent can also stop in the middle of a [session](../../../terms/agent-session.md), for example when it needs permission to run a command. When a tool needs information from a person, the Model Context Protocol calls that an elicitation. Both belong to the session and end with it, so they aren't questions in this model. An agent that needs an answer for longer than that asks a question here.

## Outside afakt

With an [integration](../project-management/integrations.md), a question can also be an issue on GitHub, and its answer a comment there. The record in afakt is the same as in any other project.

**Comments only count from the person's own account** (proposed). They're never a permission. An agent could write one with that person's token. If an answer allows a [reserved change](../change-management/permission.md#who-decides) or signs off a goal, afakt needs proof that the person is there. The issue then has a link to the question in afakt.

**Until the web UI has passkeys, such an answer goes through a command on the server's computer** (proposed). It asks for the same proof as [`afakt secret reveal`](../secrets/access.md#reveal), such as a fingerprint. The window shows the question, and the version that the answer allows.

## Open questions

1. **Is asking a person to do something also a question?** The proposal is yes, with “done” as the answer. An example is a setting that only they can change.
