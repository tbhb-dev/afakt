---
type: Architecture
title: Reviewers in the review workflow
description: Who may judge a version and what they get, with the rules for every review.
x-afakt-id: 01mb12wmjxfsg9zk6qt1kv3wme
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Reviewers, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Reviewers in the review workflow

This page says who judges in the [review workflow](index.md), with which inputs, and by which rules.

## Who may review

- **Never the maker.** For an agent, that means another agent, another session, and [a provider that didn't help](../../../agents/identity.md#providers) with this version.
- **Each review gets a new agent,** also when it's about the same subject as the last one. It [doesn't need the old conversation](../agents.md#who-gets-the-work), because it gets all earlier findings.
- **The same agent comes back only for its own verdict,** if that's missing or invalid. If the agent is gone, its provider is down, or it may not judge this version, the workflow creates another one.
- **An answer to a person's finding goes back to a person.** If the maker disputes the finding in place of a new version, only its author or the operator [can approve](../../reviews.md#verdicts). No agent gets that review, not even after a day.
- **The records say who made it.** A plan or an item has no commit, so afakt takes the provider from the link to the launch. It never reads that from a signature or a text.
- **The workflow picks the reviewer.** Neither the maker nor the starter has a say in that.
- **There's no fallback.** If every other provider is busy or down, the review waits. If each of them helped with the version, or if afakt doesn't know who made it, the operator gets a question.
- **afakt checks this before the launch,** and again before it stores the verdict.

## Inputs for the reviewer

| It gets | It doesn't get |
| --- | --- |
| The version that it judges, unchanged until the end | A later version |
| What the next table has for its subject | A summary, a list of files, the session, or the notes of the maker. Nor does it get the prompt that afakt wrote for the maker |
| All earlier findings about this subject, with their answers | A hint about the verdict that somebody hopes for |
| A workload for trials, with a copy of the repository if there is one | A way to change what it judges |

| Subject | Inputs |
| --- | --- |
| Work item, plan, or pull | The intent and its origin, word for word. The item, the plan, and the requirements behind them. For a pull, also the whole difference from the target branch, worked out by a program. If a build without a work item opened it, the [request](../build/index.md#the-record-of-a-build) takes the place of the intent, word for word |
| Change | Its reason and its steps, what the targets looked like and who saw it, what else uses them, the results of earlier attempts, the procedure, and who wrote the change |
| Explanation of a problem | First every case with the data that's still there, and then the explanation. The order is only an instruction, because both come in the same launch |
| Acceptance of a problem | The proposal with its reason, limit, and date. The problem with its severity, cases, and workarounds, and its explanation if there is one |
| Release | The version and the one before it, the notes, the pulls with their work items, and for a library, the comparison of its interface |
| Containment (proposed) | The operation, and the incident with its timeline |

Each kind of subject has one text with instructions. It's the same for every review of that kind, and nobody adds to it by hand.

## Rules for every review

The [model](../../reviews.md#reviews) has one question for each kind of subject. These come on top:

| Subject | The reviewer also asks |
| --- | --- |
| Work item | Could every criterion hold while the thing still doesn't work? |
| Plan | Which parts did nobody ask for, and does the gain justify this much code? If something gets weaker, such as a security check, is that allowed? |
| Head | Does it do more than the item or the request says? Would its new tests fail without the change? |
| Head with a design | Is there a choice in it that somebody has to make before the merge? |
| Head that only rewords text | Does each sentence still say the same? |

- **A design is a pull like any other.** Its text gets a review as code does, by somebody who tries out what a builder would have to rely on. If the operator has to decide something first, that becomes a [question](../question/index.md) that holds up the pull. Other open points can stay in the text.
- **A plan's reviewer tests its claims.** They can build a small part of it, or measure what the plan only estimates.
- **A finding says what goes wrong, and when.** It blocks only if the version can't go on without a correction. Everything else is a remark.
- **“I didn't test this” is a valid statement.** A verdict keeps it apart from “this failed”.
- **A later approval doesn't remove an earlier finding.** The verdict has to say for each open one why it no longer stands.
