---
type: Architecture
title: Review workflow
description: How afakt gets one version judged by somebody who didn't make it, with the rules for reviewers, the states and moves of the workflow, its activities, waits, faults, and records.
x-afakt-id: 01mazympc0e6qss3s99d7ks376
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Review, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Review workflow

One run gets one version of something judged, by a reviewer who didn't make it. It ends with a [verdict](../reviews.md#verdicts), or as outdated if the version isn't current any more. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The workflow of the subject, as a child: [work item](work-item.md), [goal](goal.md), or [pull](pull.md). The [overview](index.md#who-starts-what) says which one |
| ID | `review/REVIEW`, with the ID of the review's record. The record has the subject and its version |
| Ends | With the review `finished` or `withdrawn` |
| Starts | One agent for `review` at a time. It gets a second launch only to complete its verdict |

It doesn't know what comes next. From the verdict, the starter works out whether there's a fix, a new version, or a question.

A review that somebody writes on the forge doesn't need this workflow, because its verdict is there from the beginning. The integration stores both records.

## States

![A review starts in choosing. Once an agent has the work or a person has taken it, judging begins. After a day without a verdict from that person, choosing comes again. When the reviewer is finished, checking looks at the verdict, and goes back to choosing if it isn't usable. After three failed launches, or if nobody may judge the version, choosing leads to asking. An answer leads back. With a verdict for the current version, the review is finished. A change to the subject makes it outdated in each of the four states before that.](./review.d2)

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The version is current | `choosing` | Works out who [may judge it](#who-may-review) |
| `choosing` | There's a free provider that may judge it, and `MayStart` says yes | `judging` | Creates an agent with the [fixed inputs](#inputs-for-the-reviewer) |
| `choosing` | This review's agent hasn't left a valid verdict yet, and `MayStart` says yes | `judging` | Gives the same agent the review again with `Send`, and says what's missing |
| `choosing` | A person takes the review, or [only a person may judge it](#who-may-review) | `judging` | Waits for them |
| `choosing` | The third launch in a row has failed, or nobody may judge it | `asking` | Asks the operator, with a recommendation |
| `asking` | An answer is there, or a person takes the review | `choosing` | Goes on with that. The count of failed launches starts again |
| `judging` | The launch has ended, or the person has judged | `checking` | Reads the verdict |
| `judging` | A person hasn't judged within a day, and an agent may | `choosing` | Gives the review to an agent |
| `judging` | A day has passed, but no agent may judge it | `judging` | Marks the review as late, and goes on waiting |
| `checking` | The verdict is valid, and the version is still current | `finished` | Stores the verdict and closes the review, in one transaction |
| `checking` | There's no verdict, or an invalid one | `choosing` | Counts a failed launch |
| `choosing`, `asking`, `judging`, `checking` | The subject has a new version | `outdated` | Marks the review as `withdrawn` at once. If an agent is at work, the workflow stays for its verdict. It stores that one, but doesn't count it |

**An outdated review doesn't stop its agent.** The starter opens the next review at once, with another agent, and doesn't wait. The agent can finish, and its verdict stays in the history without counting. If the pull or the item is over, the starter cancels the review instead, and the agent stops.

## Who may review

- **Never the maker.** For an agent, that means another agent, another session, and [a provider that didn't help](../../agents/identity.md#providers) with this version.
- **Each review gets a new agent,** also when it's about the same subject as the last one. It [doesn't need the old conversation](index.md#who-gets-the-work), because it gets all earlier findings.
- **The same agent comes back only for its own verdict,** if that's missing or invalid. If the agent is gone, its provider is down, or it may not judge this version, the workflow creates another one.
- **An answer to a person's finding goes back to a person.** If the maker disputes the finding in place of a new version, only its author or the operator [can approve](../reviews.md#verdicts). No agent gets that review, not even after a day.
- **The records say who made it.** A plan or an item has no commit, so afakt takes the provider from the link to the launch. It never reads that from a signature or a text.
- **The workflow picks the reviewer.** Neither the maker nor the starter has a say in that.
- **There's no fallback.** If every other provider is busy or down, the review waits. If each of them helped with the version, or if afakt doesn't know who made it, the operator gets a question.
- **afakt checks this before the launch,** and again before it stores the verdict.

## Inputs for the reviewer

| It gets | It doesn't get |
| --- | --- |
| The version that it judges, unchanged until the end | A later version |
| The intent and its origin, word for word | A summary by the maker |
| The item, the plan, and the requirements behind them | The maker's prompt, session, or notes |
| All earlier findings about this subject, with their answers | A hint about the verdict that somebody hopes for |
| For a pull, the whole difference from the target branch, worked out by a program | A list of files from the maker |
| A workload with a copy of the repository, for trials | A way to change what it judges |

Each kind of subject has one text with instructions. It's the same for every review of that kind, and nobody adds to it by hand.

## Rules for every review

The [model](../reviews.md#reviews) has one question for each kind of subject. These come on top:

| Subject | The reviewer also asks |
| --- | --- |
| Work item | Could every criterion hold while the thing still doesn't work? |
| Plan | Which parts did nobody ask for, and does the gain justify this much code? If something gets weaker, such as a security check, is that allowed? |
| Head | Does it do more than the item says? Would its new tests fail without the change? |
| Head with a design | Is there a choice in it that somebody has to make before the merge? |
| Head that only rewords text | Does each sentence still say the same? |

- **A design is a pull like any other.** Its text gets a review as code does, by somebody who tries out what a builder would have to rely on. If the operator has to decide something first, that becomes a [question](question.md) that holds up the pull. Other open points can stay in the text.
- **A plan's reviewer tests its claims.** They can build a small part of it, or measure what the plan only estimates.
- **A finding says what goes wrong, and when.** It blocks only if the version can't go on without a correction. Everything else is a remark.
- **“I didn't test this” is a valid statement.** A verdict keeps it apart from “this failed”.
- **A later approval doesn't remove an earlier finding.** The verdict has to say for each open one why it no longer stands.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadReview` | Reads the review, its subject, and whether that version is still current | It only reads |
| `ChooseReviewer` | Lists the providers that didn't help, and picks one with room | It may pick another one, as long as there's no agent |
| `MayStart` | Says whether [the launch can begin](index.md#before-each-launch) | It only reads |
| `CreateAgent`, `Wait`, `Send` | The [calls for the reviewer](index.md#agents-and-their-launches) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the agent's ID to the review as soon as `CreateAgent` returns, and the link to the launch | It finds the ID and the link |
| `Ask` | The same as [for a work item](work-item.md#activities) | |
| `CheckVerdict` | Compares the draft with the rules in the next list | It only reads |
| `StoreVerdict` | Stores the verdict with its findings, if the version is still current. Otherwise, it stores the verdict and withdraws the review | It finds the verdict of that launch |

A verdict is invalid in each of these cases:

- It names another review or another version.
- It asks for changes, but has no finding.
- It approves the version, but a finding that blocks is still open.
- It leaves out an earlier finding.
- Its author isn't somebody who may judge this.

An agent's verdict is a draft in its launch's result until `StoreVerdict` accepts it. The integration then [shows it on the forge](../../../../../../../requirements/server/integration-service/verdicts-on-the-forge.yaml).

## Signals and waits

A `wake` comes when the subject has changed, when a person has taken the review or judged, or when there's an answer. The result of an agent comes straight from `Wait` or `Send`.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A reviewer with room | Another look, every minute | 1 hour, together with the agent's work. Then afakt says that it's late |
| The agent | The launch's result | The launch's own time limit |
| A person | A wake after their verdict | 1 day. Then an agent takes over, if one may judge this |
| An answer | A wake after it | 1 day |

## Pause, cancel, and failure

A review has no pause of its own. If one [covers its subject](index.md#pauses-stops-and-cancellation), no reviewer starts, and one that's at work can finish. Its verdict counts after the pause. The review of a [pull of an attempt](pull.md#pulls-of-an-attempt) doesn't wait for a pause. If somebody stops the reviewer, that pauses the subject. After the pause, the same agent gets the review again.

- **After a cancellation,** the workflow waits until the agent has stopped and withdraws the review.
- **If this workflow fails,** the agent finishes. The review is still `open`. Its starter then runs the workflow again, with the same ID. The new run waits for the end of the agent's launch, and then has the same agent complete its verdict.

## Records

It writes the verdict and its findings, the outcome of earlier findings, the reviewer, the state of the review, its questions, and the link to the launch. The review itself comes from the starter. This workflow never changes the subject.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The reviewer approves something with a mistake in it | The mistake gets into the target branch | Nothing before the merge. A failed verification or an incident shows it later | The finding becomes a `defect` | 3 × 3 = 9, critical |
| A verdict counts for a version that nobody judged | Unread code merges | `StoreVerdict` compares the versions in its transaction | Keep it, and don't count it | 3 × 2 = 6, critical |
| The reviewer helped to make the version | It overlooks its own mistakes | The second check of the author | Refuse the verdict, and choose somebody else | 3 × 2 = 6, critical |
| The maker's text gives the reviewer orders | An approval that means nothing | Nothing certain. The instructions treat the subject as data | Another review, if somebody doubts the verdict | 3 × 2 = 6, critical |
| No other provider can take the work | The version waits | The wait is past its limit | Wait, and tell somebody. Never use the maker's provider | 2 × 3 = 6, critical |
| Launches end without a verdict | Nobody has judged, and the cost grows | `CheckVerdict` | Have the same agent complete it, and ask after the third | 1 × 3 = 3 |

## Open questions

1. **Should a risky change get two reviewers?** The proposal is one for everything at first. The first row of the faults shows the price of that. afakt should count how often it happens.
2. **Can an approval come with exact edits?** It would save a round for a plan with one wrong word. The proposal is no, because the reviewer would then approve their own text.
