---
type: Architecture
title: Activities and waits of the question workflow
description: What the question workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmk9fgdthajs8cascctv
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the question workflow

This page lists what the [question workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadQuestion` | Reads the question with its subject and answers, and the state of what waits | It only reads |
| `FindAnswers` | Lists earlier answers about the same subject | It only reads |
| `OfferAnswer` | Gives an earlier answer to the running launch | The agent gets the same text again |
| `SendQuestion` | Writes the time when the question went out. From then on, the person's list and the integration have it | The time is there already |
| `AcceptAnswer` | Checks the answer, and sets `Answered` in the same transaction | The question is `Answered` already |
| `Withdraw` | Sets `Withdrawn`, with the reason | The question is `Withdrawn` already |

After `AcceptAnswer` and `Withdraw`, everything that waited gets a wake.

## Signals and waits

`wake` arrives after an answer, after a change to the subject, and at the end of the waiting work.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| The agent that asked, with an earlier answer in hand | A wake after its reply | 10 minutes, and then the question goes out |
| The person | A wake after the answer | 1 day, and then the reminders start |

## Records

It writes the state of the question, the time when afakt sent it, and the reason for a withdrawal. The question comes from the asker, and the answer from the person. A sign-off becomes a [validation](../../requirements.md#validations), but the [goal workflow](../goal/index.md) writes that.
