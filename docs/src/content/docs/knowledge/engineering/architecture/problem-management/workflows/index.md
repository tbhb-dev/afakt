---
type: Index
title: Workflows of problem management
description: How Temporal workflows take a problem from its first case to the evidence that its cause is gone. Covers who starts which workflow, the limits for agents that nobody asked for, what incidents have to deliver, and what the model still lacks.
status: draft
updated: "2026-12-29"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of problem management

Which records there are is up to the [problem model](../index.md). These pages say what moves them. For that, afakt has two workflows in Temporal. None of it has code yet, and everything here is a proposal.

| Workflow | One run takes care of | It ends when |
| --- | --- | --- |
| [Problem](problem.md) | One problem, from its first case to its end | The problem is `solved`, `accepted`, or `dropped` |
| [Case data](case-data.md) | The copy of the logs and measurements of one failure | The copy is no longer in use, and it's deleted |

**The copy has a workflow of its own,** because it can't wait for a problem. A product's logs often last only days. The first failed launch doesn't open a problem, and an investigation of the second one needs the data of both.

**An investigation doesn't have one.** Like the watch after the fix, it's a step of the problem workflow. For the fix itself, there's a [work item](../../work-management/workflows/work-item.md) with its own workflow.

## Who starts what

![The work service starts the case data workflow when a failure needs its data kept, and the problem workflow when a problem opens. The problem workflow starts the review of an explanation or of a proposal to accept. It also writes the work items for the fixes, and the work service starts their workflows. The work service does the same for a change that an investigation requests, and for each question. Dashed lines mark everything that these pages don't describe.](./starts.d2)

Each kind of start has one starter, as in [work management](../../work-management/workflows/index.md#who-starts-what):

| Start | Only starter | When |
| --- | --- | --- |
| Problem workflow | The work service | A problem opens, also when it opens again |
| Case data workflow | The work service | A failure [needs its data kept](case-data.md#which-failures-get-a-copy) |
| Work of the kind `investigate` | The problem workflow | The problem has [a reason and the turn](problem.md#the-start-of-an-investigation) |
| Review of an explanation, or of a proposal to accept a problem | The problem workflow | A version needs a verdict |
| Work of the kind `verify` for an explanation | The problem workflow | The fixes are in use, and [a test decides](problem.md#the-watch-or-a-test) |
| Work item workflow | The work service, as for every item | The problem workflow has written the item for a fix |
| Change workflow | The work service, as for every change | An `investigate` agent has requested a change in a test environment |
| Question workflow | The work service, as for every question | An agent or the problem workflow asks |

**Builds and attempts don't start here.** The problem workflow writes work items, and each item then needs its own review. If a fix alters something outside the code, the plan of its item contains the change.

### The first case

One function of the work service finds the problem for a failure or creates one. It's called `AddCase`, and it's the only call that attaches a failure to a problem. In one transaction, it looks for a problem [with the same key](#gaps-in-the-model) and adds the case. It creates a problem only if there's none. If the same failure happens twice at the same moment, there's still only one problem.

**A case never goes back to a problem that it didn't fit** (proposed). `AddCase` leaves that problem out, and also its duplicates. If more than one other problem has the key, an `open` one comes first, and then the one with the newest case.

The [signs](../problems.md#when-afakt-opens-a-problem) that lead to a call are in the model, and these are the callers:

| Sign | Who calls `AddCase` |
| --- | --- |
| An incident | The [workflow for incidents](#what-incidents-have-to-deliver) |
| A failed launch, check, or merge | The work service, when it stores the failure. For the first one, it only stores what failed. The second one within 90 days, for another subject, opens the problem, with both as cases |
| The same failure again, although its cause has a `defect` | For an incident, its workflow, once it's `restored`. The older `defect` doesn't count as a known cause (proposed). For any other failure, the work service, without waiting for a second one |
| A failure that a finished work item should have ended | The same |
| A budget that runs out | The program that works out the objectives |
| A suspicion | The person or the agent that has it, with a command |

What happens next depends on the problem that it finds:

| The problem is | A new case |
| --- | --- |
| `open` | Wakes its workflow, which looks [whether the explanation still counts](problem.md#new-cases) |
| `solved` | Opens it again, unless the case is about an old version of a library |
| `accepted` | Counts. At the limit of the acceptance, the problem opens again. Its date does the same, without a case. A severity that rises to 3 or 4 also opens it, for [a question to the operator](problem.md#acceptance) |
| `dropped` | Opens it again. For a duplicate, the older problem gets the case |

**A failed launch, check, or merge isn't a case if an active fault explains it** (proposed), as in the [count of failed launches](../../work-management/waiting.md#kinds-of-wait).

## How they work

The [rules of work management](../../work-management/workflows/index.md#how-they-work) apply here too. The records decide, and the only signal is `wake`. Every five minutes, the look at everything open sends it as well. That also starts a missing workflow. Both workflows run on the Temporal worker in the server.

- **A state on these pages is a step of the workflow.** The record of a problem keeps only [its four states](../problems.md#states).
- **Each workflow changes only its own record,** with two exceptions. The cases of a [duplicate](problem.md#duplicates) move to the older problem in one transaction. `AddCase` does the same with a case that doesn't fit.

### Agents

A workflow never creates a launch. It uses the [calls for agents](../../work-management/workflows/index.md#agents-and-their-launches), and writes the agent's ID to its record between `CreateAgent` and `Wait`.

| Work | Subject | Agent |
| --- | --- | --- |
| `investigate` | The problem | A new one for each investigation. After a refused version, the one that wrote it |
| `review` | The review | [For each review a new one](../../work-management/workflows/review.md#who-may-review). It never took part in the investigation, and never wrote the proposal |
| `verify` | The explanation | A new one. It had no part in the investigation, its reviews, or the fixes |

**In the first build, an agent has one launch,** and its answer is the result. That's enough for all three. Until `Send` exists, a new agent corrects a refused version, with all the records.

**The next investigation gets a new agent** because the last one would defend its own explanation. The records tell the new one what the last one ruled out.

## Agents that nobody asked for

Nobody asks for an investigation, so it needs limits. The operator sets these limits for each project. Their first values are guesses:

| What | First value | At the limit |
| --- | --- | --- |
| Agents that the problem workflows of a project have at work, for all three kinds | 1 | The others wait for [the turn](problem.md#the-turn) |
| Launches for `investigate` about one problem, since the operator's last answer about it | 3 | The next one needs [an answer from the operator](problem.md#the-third-investigation) |
| Open work items of a project that remove causes, and that a problem workflow wrote | 5 | The next fix waits for [room](problem.md#from-the-explanation-to-the-fixes) |
| Everything else that an explanation leads to | The [limits for improvements](../../work-management/origins.md#limits-for-improvements) | The same as for a loop |

- **A program opens problems and counts cases,** and a program runs the watch. The copies don't need an agent either. A hundred failures in one night then cost storage, and no launches.
- **A fix has agents of its own,** which its work item workflow starts. The third limit is there for them.
- **A person can go past the third limit** and let a fix start at once, because that's a request. Nobody can go past the first one, but a problem that a person asks about comes first.

## What incidents have to deliver

The workflows for incidents are a design of their own. This side expects the following from them:

1. **They call `AddCase` at two points.** One is when the incident is `restored` and nobody knows the cause. The other is after the time to watch, if there's a `defect`, but nobody other than the responder has approved its explanation of the cause.
2. **They leave the problem workflow and its agents to this side.** An incident can be `closed` as soon as the problem or the `defect` is there. By then, nobody has to know the cause.
3. **Each incident says what failed.** The [comparison of failures](#gaps-in-the-model) needs that. The investigation also needs the product, the places, the suspects, and the timeline.
4. **They don't copy logs.** The work service starts [the only copy](case-data.md#which-failures-get-a-copy) when the incident opens. The incident workflow waits for it before a step that would destroy logs, but only for a minute.
5. **At its start, an incident only reads.** Its workflow looks for the problem with the same key, in the same order as `AddCase`, and gives the workarounds to the responder. That doesn't add a case.
6. **The incident workflow records on the problem which workarounds the responder used,** and what each one did. This side only reads that.
7. **A fix can be a suspect,** like any other change or release. Until that incident is over, the problem [can't be `solved`](problem.md#conditions-for-the-end).

## Pauses, stops, and cancellation

| What happens | Problem workflow | Case data workflow |
| --- | --- | --- |
| Somebody [pauses](../../work-management/waiting.md#pauses) the problem | It starts nothing new. What runs can finish, and then the turn goes to another problem. Cases, verdicts, and answers still arrive. The problem can't end before the pause does | It goes on |
| Somebody stops one of its agents | The problem gets a pause in the name of whoever did that. The stopped launch doesn't count as an investigation | Has no agents |
| The operator stops everything, or safe mode begins | In the first case, its agents stop. It starts nothing until the operator has ended safe mode | It goes on, because it only reads and starts nothing. Otherwise, the logs could expire in the meantime. If the database is the reason for safe mode, it waits |
| Somebody drops the problem | It cancels its review and its agent, waits until both have stopped, and ends | It goes on until nothing needs the copy |
| Somebody cancels the workflow itself | The next wake starts it again | The same |
| The workflow fails | Its agent finishes. The next wake starts the workflow again, and it takes the state that follows from the records | The next wake starts it again. It finds what's copied already |

**A pause of a problem doesn't cover its fixes** (proposed). They're work items of their own, and an item can also have another origin. Whoever wants to hold back a fix pauses that item.

## Time limits

The [limits of work management](../../work-management/workflows/index.md#time-limits) apply here too, for example to launches. These are new, and first guesses:

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| An activity that only waits, for example for an agent | 5 minutes, with a heartbeat every 30 seconds | No limit on its tries. The launch that it waits for has one |
| The copy from one source | 5 minutes, with a heartbeat | Until the source [has deleted the data](case-data.md#sources) |
| One count of the watch | 1 minute | 10 minutes. The next count is a day later anyway |

## Gaps in the model

The workflows need more than the [problem model](../index.md) has today. Each is a proposal, and its reason is here or on the page.

| Gap | Proposal |
| --- | --- |
| When do two failures look the same? | They have the same product and kind, and the same name of what failed. That's the alarm or the check of the environment for an incident, the test for a check, and the kind of work with the reason for a launch or a merge. Time and place don't count. Together, these three are the key of a failure |
| Which record has the [copy of the data](case-data.md)? | A record of its own, with the failure, its sources, and what's missing. The [open question](../causes.md#open-questions) about it proposes only the copy |
| How long does the copy stay? | [90 days longer](case-data.md#the-end-of-a-copy) than anything needs it, because the second failure and a problem that opens again need it too |
| May an investigation say more than the causes? | Yes. There are [three more results](problem.md#results-of-an-investigation), such as an older problem with the same cause |
| Can one case lead to one investigation after another? | No. A [reason counts once](problem.md#the-start-of-an-investigation) |
| Which investigations count toward the [third](problem.md#the-third-investigation)? | All since the operator's last answer, and not only those without an approved explanation. A cause that's still unknown costs as much |
| What counts as a [chance for the failure](problem.md#the-watch-or-a-test)? | The proof in the explanation says it. The reviewer then judges it before there's a fix |
| Who sets the severity? | A program, from the cases. An agent can raise it. To lower it takes the operator. Otherwise, an agent could lower it to [accept the problem itself](problem.md#acceptance) |
| Does a severe problem end after 90 days without a case? | Not by itself. With a severity of 3 or 4, the operator [gets a question](problem.md#moves), because `dropped` would otherwise be a way around their yes |
| Does an acceptance hold if the severity rises to 3 or 4? | No. The problem opens again, and the operator [gets a question](problem.md#acceptance). Otherwise, a severe problem could stay accepted with only an agent's yes |
| Can a problem be over [while a fix is open](problem.md#open-fixes)? | Not while the fix is for a cause in the newest approved explanation. A duplicate can, because its fixes move |

### Gaps in work management

| Gap | Proposal |
| --- | --- |
| How do reviews keep to [the turn](problem.md#the-turn)? | `MayStart` gets one more condition. If the launch is about a problem, that problem has the turn |
| Does a fix with a high risk need the operator? | Yes. An item from a problem [doesn't need a yes](../../work-management/origins.md#rights-of-each-origin) if the product then does again what it did before. A fix needs one all the same if it alters rights, reviews, checks, or limits, or if nobody can undo it by going back to the commit before. These are the facts that make the [risk](../../work-management/origins.md#risk-of-an-improvement) of an improvement `high` |
| What are the [other items](problem.md#from-the-explanation-to-the-fixes) from an explanation, such as a new alarm? | Improvements. The same risks and limits apply, because they make the product do something new |
| Which waits are missing? | The turn and the room for a fix, each with a limit of 1 day. A fix that's `done` but not in use everywhere gets 7 days, and the watch 90 |
| What does the [reviewer of an explanation](../../work-management/workflows/review.md#inputs-for-the-reviewer) get? | First the data of every case, and then the explanation with the earlier findings. The order is only an instruction, because both come in the same launch |

## Not on these pages

- **A loop that looks for improvements.** Here, a failure has to happen first, or somebody has to suspect one. A loop that searches by itself is another [origin](../../work-management/origins.md), and its items go through the same work item workflow.
- **How a fix gets to its users.** Merges, releases, and changes do that. This side only reads whether it's there. Whether builds, checks, and deployments get a design of their own isn't decided.
- **Objectives and their budgets.** They [have their own pages](../../service-levels/budgets.md), and only call `AddCase`.

## Open questions

1. **Is one agent for each project enough?** The proposal is yes, because most problems wait for their second case anyway. If the turn is often the longest wait, the operator can raise the number.
2. **Does a pause of a problem cover its fixes too?** The proposal is no. The price is a pause for each item, if the operator wants all the work to stop.
