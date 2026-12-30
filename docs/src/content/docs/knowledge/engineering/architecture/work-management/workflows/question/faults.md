---
type: Architecture
title: Faults of the question workflow
description: What a pause, a stop, or a failure does to a question, and the faults of the question workflow with their scores.
x-afakt-id: 01mb12wmkefn7bfwtj873g1gjf
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the question workflow

This page says what stops the [question workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

- **A pause doesn't stop a question.** The person can answer, and the work goes on [after the pause](../common-rules.md#pauses-stops-and-cancellation).
- **A stop of everything doesn't either.** This workflow never starts an agent, and the operator may need to see its questions right then.
- **If somebody drops the waiting work,** the question ends as `Withdrawn`. Nobody cancels this workflow.
- **After a failure,** the next run finds the answer in the database, if there is one. A reminder may come twice.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A comment with a person's token comes from an agent | Work goes on that nobody allowed | The proof that the person was there, for everything reserved. For other answers, only the history | Refuse it. The operator can answer again, and the newest answer counts | 3 × 2 = 6, critical |
| An answer counts for a subject that has changed | The work follows a decision about something else | `AcceptAnswer` compares the versions | Keep the question open, and show the difference | 3 × 2 = 6, critical |
| An old answer fits only at first sight | An agent takes the wrong way | The review of what it makes | The reviewer sees the link to that answer | 2 × 2 = 4 |
| The question never gets to the forge | A person who looks only there doesn't see it | The integration's list of changes to send | The list in afakt has it, and so does the message for the day | 1 × 3 = 3 |
| A second agent asks while the same question is open | The person sees it twice | The search also looks at open questions | Show the second one under the first, and give one answer to both | 1 × 3 = 3 |
| The answer is there, but the work doesn't go on | Hours pass after a quick answer | The [look every five minutes](../faults.md#common-faults) | Wake the work again | 1 × 2 = 2 |
