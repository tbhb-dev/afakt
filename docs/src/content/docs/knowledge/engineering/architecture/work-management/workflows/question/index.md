---
type: Architecture
title: Question workflow
description: How a question gets to a person and the answer back to the work, with the states of the workflow, reminders, and answers.
x-afakt-id: 01mazympqte5kv0fd80jj4g84e
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Question workflow

This workflow takes one [question](../../questions.md) to a person and the answer back to the work. First, it looks for an earlier answer, because nobody wants to answer twice. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](../index.md#who-starts-what), as soon as an agent or a workflow has written the question |
| ID | `question/QUESTION`, with the ID of the question's record |
| Ends | With the question `answered` or `withdrawn`. If somebody answers it again later, the next wake starts a new run |
| Starts | Nothing. It wakes the workflows that wait |

Asking a person to do something is also a question, with “done” as the answer. If an agent needs work from another agent, it writes a [work item](../../work-items.md) or a [change](../../../change-management/changes.md).

These pages have the rest:

- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![A question starts in searching. With an earlier answer and an asker who still waits, offering comes next. Without them, the question is open at once. Offering ends as withdrawn if the earlier answer is enough. Otherwise, or without a reply in time, the question is open too. When the person answers, it's answered, and when nobody needs it any more, it's withdrawn.](./states.d2)

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The question is new | `searching` | Runs `FindAnswers` |
| Start | Somebody has changed an answer | `answered` | Wakes the waiting work again |
| `searching` | There's an answer about the same subject, and the launch that asked still runs | `offering` | Gives that answer to the agent |
| `searching` | There's one, but that launch has ended | `open` | Sends the question, with the earlier answer next to it |
| `searching` | There's none, or a workflow asks because of a limit | `open` | Sends the question |
| `offering` | The agent replies that this is enough | `withdrawn` | Links the earlier answer as the reason |
| `offering` | The agent still needs an answer, or 10 minutes are over | `open` | Sends the question |
| `open` | The person has answered | `answered` | Checks the answer, and wakes the waiting work |
| `open` | The subject has changed | `open` or `withdrawn` | Tells the agent, which can withdraw the question. If its launch is over, the question ends |
| `open` | All the waiting work is over | `withdrawn` | Says so in the question |
| `open` | A day has passed | `open` | Marks it as late |

The model doesn't have `searching` and `offering` yet. During both, the record is `open`, but the person doesn't see it. A new part makes that possible: the time when afakt sent the question (proposed).

## Before a question goes out

- **The search compares the subject,** such as the plan or the pull, and then the text. The newest answer comes first. It shows its date and its version of the subject.
- **An earlier answer doesn't apply by itself.** Only the asker can say that it fits.
- **A question from a workflow has a recommendation too.** After three failed launches, it lists the three reasons and says what afakt would do.
- **The question says what waits for it.** Often that's nothing, because the agent can go on with its own recommendation and undo it later.

## Reminders

A question has no last day. Without an answer, nothing happens by itself, and the recommendation doesn't come into force.

1. At once, the question is in the [person's list](../../waiting.md#the-list-for-one-person), and as an issue on the forge if the project has that setting.
2. After a day, the entry turns late. The message for the day names it, with the work that it holds up.
3. Each following day, the same message names it again, for as long as it's open.

Two or more late questions still make one message.

## Answers

Before this workflow hears of an answer, it's in the database. The web UI, the command, and the integration each write it there in the same request, so a restart can't lose one. Then `AcceptAnswer` checks three points:

1. Its author is the person whom the question is for, and not an agent.
2. If the answer allows something [reserved](../../../change-management/permission.md#who-decides) or signs off a goal, there's proof that the person was there. A comment on the forge never has that.
3. Since the person saw it, the subject hasn't changed.

If the second or third one fails, the question is still `open`, and says what's missing. Whoever waits reads [the person's own words](../../questions.md#answers), and never a summary. If an agent asked and its launch has ended, the workflow behind that work gives the answer to [the same agent](../agents.md#who-gets-the-work), in its next launch.

**A newer answer replaces the older one.** The waiting work may have started by then. Its workflow gets a wake and shows the change, but this one doesn't stop anything.

## Open questions

1. **Does the search use an agent?** The proposal is no at first. A program can find the answers about the same subject. A search by meaning can follow if questions repeat across subjects.
2. **Should a reminder get louder?** The proposal is no. Work that waits [isn't an emergency](../../waiting.md#when-something-takes-too-long).
