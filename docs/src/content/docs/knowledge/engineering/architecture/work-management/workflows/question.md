---
type: Architecture
title: Question workflow
description: How afakt gets a decision or a fact from a person, from the search for an earlier answer to the work that goes on. Covers the states and moves of the workflow, its activities, reminders, faults, and records.
x-afakt-id: 01mazympqte5kv0fd80jj4g84e
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Question, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Question workflow

This workflow takes one [question](../questions.md) to a person and the answer back to the work. First, it looks for an earlier answer, because nobody wants to answer twice. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), as soon as an agent or a workflow has written the question |
| ID | `question/QUESTION`, with the ID of the question's record |
| Ends | With the question `answered` or `withdrawn`. If somebody answers it again later, the next wake starts a new run |
| Starts | Nothing. It wakes the workflows that wait |

Asking a person to do something is also a question, with “done” as the answer. If an agent needs work from another agent, it writes a [work item](../work-items.md) or a [change](../../change-management/changes.md).

## States

![A question starts in searching. With an earlier answer and an asker who still waits, offering comes next. Without them, the question is open at once. Offering ends as withdrawn if the earlier answer is enough. Otherwise, or without a reply in time, the question is open too. When the person answers, it's answered, and when nobody needs it any more, it's withdrawn.](./question.d2)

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

1. At once, the question is in the [person's list](../waiting.md#the-list-for-one-person), and as an issue on the forge if the project has that setting.
2. After a day, the entry turns late. The message for the day names it, with the work that it holds up.
3. Each following day, the same message names it again, for as long as it's open.

Two or more late questions still make one message.

## Answers

Before this workflow hears of an answer, it's in the database. The web UI, the command, and the integration each write it there in the same request, so a restart can't lose one. Then `AcceptAnswer` checks three points:

1. Its author is the person whom the question is for, and not an agent.
2. If the answer allows something [reserved](../../change-management/permission.md#who-decides) or signs off a goal, there's proof that the person was there. A comment on the forge never has that.
3. Since the person saw it, the subject hasn't changed.

If the second or third one fails, the question is still `open`, and says what's missing. Whoever waits reads [the person's own words](../questions.md#answers), and never a summary. If an agent asked and its launch has ended, the workflow behind that work gives the answer to [the same agent](index.md#who-gets-the-work), in its next launch.

**A newer answer replaces the older one.** The waiting work may have started by then. Its workflow gets a wake and shows the change, but this one doesn't stop anything.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadQuestion` | Reads the question with its subject and answers, and the state of what waits | It only reads |
| `FindAnswers` | Lists earlier answers about the same subject | It only reads |
| `OfferAnswer` | Gives an earlier answer to the running launch | The agent gets the same text again |
| `SendQuestion` | Writes the time when the question went out. From then on, the person's list and the integration have it | The time is there already |
| `AcceptAnswer` | Checks the answer, and sets `answered` in the same transaction | The question is `answered` already |
| `Withdraw` | Sets `withdrawn`, with the reason | The question is `withdrawn` already |

After `AcceptAnswer` and `Withdraw`, everything that waited gets a wake.

## Signals and waits

`wake` arrives after an answer, after a change to the subject, and at the end of the waiting work.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| The agent that asked, with an earlier answer in hand | A wake after its reply | 10 minutes, and then the question goes out |
| The person | A wake after the answer | 1 day, and then the reminders start |

## Pause, cancel, and failure

- **A pause doesn't stop a question.** The person can answer, and the work goes on [after the pause](index.md#pauses-stops-and-cancellation).
- **A stop of everything doesn't either.** This workflow never starts an agent, and the operator may need to see its questions right then.
- **If somebody drops the waiting work,** the question ends as `withdrawn`. Nobody cancels this workflow.
- **After a failure,** the next run finds the answer in the database, if there is one. A reminder may come twice.

## Records

It writes the state of the question, the time when afakt sent it, and the reason for a withdrawal. The question comes from the asker, and the answer from the person. A sign-off becomes a [validation](../requirements.md#validations), but the [goal workflow](goal.md) writes that.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A comment with a person's token comes from an agent | Work goes on that nobody allowed | The proof that the person was there, for everything reserved. For other answers, only the history | Refuse it. The operator can answer again, and the newest answer counts | 3 × 2 = 6, critical |
| An answer counts for a subject that has changed | The work follows a decision about something else | `AcceptAnswer` compares the versions | Keep the question open, and show the difference | 3 × 2 = 6, critical |
| An old answer fits only at first sight | An agent takes the wrong way | The review of what it makes | The reviewer sees the link to that answer | 2 × 2 = 4 |
| The question never gets to the forge | A person who looks only there doesn't see it | The integration's list of changes to send | The list in afakt has it, and so does the message for the day | 1 × 3 = 3 |
| A second agent asks while the same question is open | The person sees it twice | The search also looks at open questions | Show the second one under the first, and give one answer to both | 1 × 3 = 3 |
| The answer is there, but the work doesn't go on | Hours pass after a quick answer | The [look every five minutes](index.md#common-faults) | Wake the work again | 1 × 2 = 2 |

## Open questions

1. **Does the search use an agent?** The proposal is no at first. A program can find the answers about the same subject. A search by meaning can follow if questions repeat across subjects.
2. **Should a reminder get louder?** The proposal is no. Work that waits [isn't an emergency](../waiting.md#when-something-takes-too-long).
