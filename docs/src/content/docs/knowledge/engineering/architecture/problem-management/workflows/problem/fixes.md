---
type: Architecture
title: Fixes, the watch, and acceptance in the problem workflow
description: How an explanation leads to fixes, how afakt shows that they worked, and how somebody accepts a problem instead.
x-afakt-id: 01mb12wmndecqrrfv025zhen0y
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:00Z"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: "Fixes, watch, and acceptance", order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Fixes, the watch, and acceptance in the problem workflow

This page says what follows in the [problem workflow](index.md) once somebody knows the cause.

## From the explanation to the fixes

`OpenFixes` is a program. It runs only while the newest version of the explanation has an approval and isn't out of date. For each cause that has to go, it writes a work item:

| Part of the item | Comes from |
| --- | --- |
| Intent | The cause, with the problem as its [origin](../../../work-management/origins.md) |
| Criteria | The proof of the explanation |
| System | The part of the product that has the cause |

- **The approval of the explanation isn't one for the item.** The [work item workflow](../../../work-management/workflows/work-item/index.md) has it reviewed like any other. A plan can remove the cause with pulls or [changes](../../../change-management/index.md), or with both.
- **One item for each cause.** If the cause already has an open `Defect`, that one counts. If the same cause is back after a fix, it gets a new item.
- **The fix waits if there's no room.** A project has at most [five open items](../common-rules.md#agents-that-nobody-asked-for) of this kind. The next one goes to the problem with the highest severity, and then to the oldest.
- **If the cause is in another project's product,** a problem opens there too, [as the model proposes](../../problems.md#open-questions). Here, a fix makes this product cope with it, or somebody accepts the problem.

**The rest of the explanation helps the next time,** such as a better alarm or a check. `OpenFixes` writes these items [as improvements](../gaps.md#gaps-in-work-management), each with its risk. If one is over a limit, it stays in the list of the explanation and gets its item when there's room, for as long as the problem is open. After that, a person can still have it written. The problem never waits for them.

### Open fixes

**A problem can't be over while a fix for one of its causes is open.** Only the causes in the newest approved explanation count. Otherwise, somebody would work on a problem that everybody has agreed to live with. `EndProblem` refuses it, and names the items. As soon as they're `Done` or `Dropped`, the end goes on by itself. A duplicate can end at once, because its fixes move. If the older problem is `accepted`, they don't open it, and go on like any other item (proposed).

A cause can be missing from the newest approved explanation while its fix is still open. That fix goes on like any other item, and the problem can end without it.

### Places

A place is an [environment](../../../change-management/environments.md#environments) or, for a library or an app, a release. `ReadPlaces` answers for each place with a case whether every fix is in use there, as the [conditions for solved](../../problems.md#conditions-for-solved) say. A place that no longer exists doesn't count. This workflow doesn't bring a fix anywhere.

If a fix still isn't in use somewhere after 7 days, afakt tells somebody and goes on waiting.

## The watch or a test

`StartWatch` stores how the problem can end, before the first count:

1. It takes the chances from the proof. Examples are the runs of a test, the deployments in an environment, or the days.
2. It works out the number of chances that led to one case. Only the time before the first fix was in use counts.
3. Three times that number is the [length of the watch](../../problems.md#the-watch).
4. With only one case, without a way to count, or if the watch would take more than 90 days, a test decides instead.

**Nobody can change these numbers after the fix.** They come from the records and from an explanation that somebody has reviewed. Whoever wrote the fix can't make the watch shorter.

**`CountWatch` runs once a day** and after each wake. A chance counts only if it came after the last place got its fix, and if somebody would have noticed the failure. It leaves out the time in which a detector or an alarm was off.

**The test is the proof of the explanation.** If a check has already run it on a merged commit with every fix, and it failed without them, that's the result. Otherwise, an agent for `Verify` runs it. A missing result isn't a failure, and the agent completes it.

### Conditions for the end

`EndProblem` checks these for `solved`, in the transaction that ends the problem:

1. The newest version of the explanation has an approval, and isn't out of date.
2. Each cause in it that has to go has an item that's `Done`.
3. Each place with a case has every fix.
4. The watch is over, or a verification of this version has passed. Its author had no part in the fix.
5. No open incident has one of the fixes among its suspects (proposed). A fix that breaks something else hasn't helped.
6. No pause covers the problem.

It then writes the verification. If a case arrives a moment later, the problem opens again.

## Acceptance

A proposal to [accept the problem](../../problems.md#acceptance) comes from an investigation, or from a person in `waiting`. It has the reason, a limit, and a date. The severity says who decides:

| Severity | Who decides |
| --- | --- |
| 1 or 2 | A review by an agent that didn't write the proposal |
| 3 or 4 | The operator, with an answer to a question |

- **A verdict or an answer counts for one version of the proposal,** and `EndProblem` compares that and the severity again. If the severity has risen since the verdict, the operator decides.
- **After the end, a yes doesn't cover a higher severity** (proposed). If the severity of an `accepted` problem rises to 3 or 4, the problem opens again and the operator gets the question. It doesn't matter whether a case, a duplicate, or an agent has raised it, or who said yes before.
- **Only the operator lowers a severity** (proposed), so nobody can turn a severe problem into a small one to avoid the question.
- **A no is final for that proposal.** The next one needs another investigation or a person.

**This workflow doesn't wait for any of that.** The work service counts the cases, and has a timer for the date. It also compares the severity each time that changes. Each of the three can open the problem again.

### Who can drop a problem

If the severity is 1 or 2, any person who may work in the project can. If it's 3 or 4, it takes the operator. An agent can't. It needs an approved explanation, which says that the problem is a duplicate or can't happen.
