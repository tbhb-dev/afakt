---
type: Architecture
title: Changes
description: The parts of a change, and how it gets done. Covers steps and their ways back, attempts and their failures, programs, agents, and people, changes from outside, and work items.
x-afakt-id: 01mayqehxpfq1vnbpfdgf00g24
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:50:00Z"
tags: [afakt, change-management, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Changes

A **change** alters something that isn't a file in a repository, such as an [environment](environments.md#environments) or an account. It belongs to one [project](../project-management/index.md).

This page is a proposal, except for the [settled points](index.md#settled-points).

## Parts of a change

| Part | Meaning | Number |
| --- | --- | --- |
| Title and reason | What's different at the end, and why | 1 |
| [Targets](environments.md#targets) | What it alters | 1 or more |
| [Steps](#steps) | What happens, in order | None at first, then 1 version at a time |
| [Attempts](#attempts) | The tries to carry out the steps | Any. At most one succeeds |
| [State](#states) | One of the three states | 1 |
| Blockers | Changes and pulls that have to be over first. They can't form a circle | Any |
| [Work items](#work-items-of-a-change) | What it's for | Any |

## Steps

The steps are to a change what the head is to a pull. Reviews ask about one version of them. A version also says what the targets looked like when somebody wrote it, and which [procedure](permission.md#routine-procedures) it follows, if there is one.

| Part of a step | Meaning |
| --- | --- |
| Action | What a program, an agent, or a person does |
| Target | What this step alters |
| Check | How a program finds out that it worked, and how long that can take |
| Way back | How to return, if that's possible |

Not every step can be undone:

| Way back | Meaning | Example |
| --- | --- | --- |
| `undo` | The earlier state comes back | The release before this one, or the old DNS record |
| `remake` | It's gone, but afakt can make another one that does the same | A virtual machine, or a saved image |
| `none` | Nobody can bring it back | Data without a copy, a deleted key, or a message to users |

- **Steps without a way back come last,** after every other check has passed.
- **Each step can run twice.** If an action can't, it first looks whether it has happened already.
- **A big step becomes two or more.** A release can go to a tenth of the users first, and to the others after the check.

## States

| State | Meaning |
| --- | --- |
| `open` | It should happen, and isn't over |
| `done` | An attempt succeeded |
| `dropped` | Nobody is going to do it. The change says why, and names the one that replaces it, if there is one |

As with a [work item](../work-management/work-items.md#progress), everything else follows from other records. That includes whether a change is ready, what it waits for, and for how long.

Going back after `done` is a new change. Its steps can come from the ways back of the first one.

## Attempts

An **attempt** carries out one version of the steps, from the first to the last. After a failure, the next try is another attempt, and the reason for each failure remains.

| Part | Meaning |
| --- | --- |
| Version | The steps that it carries out |
| Reason | The verdict, the answer, or the routine procedure that allowed it |
| Requester | Who asked for it. That can also be a program |
| Results | For each step, `done`, `failed`, `undone`, or `unknown`. Each has a time and its evidence |
| State | One of the next four |

| State | Meaning |
| --- | --- |
| `running` | The steps are under way, or it waits for a check |
| `succeeded` | It finished the last step, and every check passed |
| `undone` | It failed, and its targets are as they were before. Checks show that |
| `halfway` | It ended, and a target is neither as before nor as wanted |

**afakt records the results itself,** from the programs that it ran and the requests that it [passed on](permission.md#access-for-one-attempt). It doesn't believe what an agent says about its own steps.

## Failed attempts

If a step or its check fails, afakt goes back. It starts with the failed step, because that one may have worked in part. Then it goes back over the earlier ones, in reverse order. Nobody has to approve that, because the ways back belong to the version that they reviewed. The attempt is then `undone`, and the change is still `open`.

Sometimes that doesn't work, because a way back fails too, or because a step without one has already happened. Somebody can also stop an attempt in the middle. Then it's `halfway`:

1. **The change can't be over.** It can't be `dropped` until a check shows that nothing breaks if its targets stay the same.
2. **The attempt keeps its targets.** Other changes can't start there, unless they belong to an incident. An older one that's `halfway` too can also go on.
3. **An agent looks first.** Its work is `prepare`, and it reads the targets, because a step can have worked although its answer never arrived.
4. **New steps lead forward or back,** starting from what's there now. They need a review like any others. An attempt that leads back ends as `undone` and not as `succeeded`, so the change is still `open`.

**Each step needs a [permit](../fdir/responses.md#restrictions) of its own.** After a stop, there are none, and the next step can't start. That holds even without a word about the stop, for example because Temporal is down at that moment.

If users notice something, that's also an incident. After the third failed attempt in a row, afakt stops and asks the operator. As with launches, a failure that [a known fault explains](../work-management/waiting.md#kinds-of-wait) doesn't count.

## Programs, agents, and people

| Who | How | How afakt knows what happened |
| --- | --- | --- |
| Program | afakt runs it in a workflow, or asks an outside system such as Argo CD through an [integration](../project-management/integrations.md) | From its answers |
| Agent | afakt creates one for `operate`, for steps that need judgment | From the requests that afakt passed on |
| Person | afakt files a [request](../request-management/requests.md#kinds) of the kind `Action` with the step. An example is a sign-in at a provider | From the request's ending |

One attempt can have steps of all three kinds. The check is the same for each, and a step by hand is as certain as one by a program. A step for a person has a time limit too. After that, it has failed, and the attempt goes back. Agents get only the steps that a program can't do.

## Changes from outside

Somebody can edit a DNS record by hand, and an app can update itself. An integration that can read the target notices it, either through an event or by comparing from time to time. afakt then writes a change that's already `done`. As with a [merge on the forge](../work-management/pulls.md#merges), the attempt says what was missing, such as a review.

- **Sometimes nobody knows who did it.** Then the operator hears about it at once, because it could be a break-in.
- **Sometimes it's the late end of a step.** An outside system can finish one after a stop, when the attempt is `halfway` already. The change then names that attempt.
- **Sometimes a file says something else now.** Then either a pull brings them in line, or a new change brings the target back.
- **What no integration can read stays unknown.** The next change to that target finds it, because afakt reads the target before each attempt.

## Work items of a change

A change can have any number of [work items](../work-management/work-items.md), and a work item any number of changes. Goals have none, because their children have them. A routine change often has no work item, and neither does one that starts by itself.

Some work items have only changes and no pull. Suppose that a database needs a bigger disk. Its item has one change, and a criterion such as “half of the disk is free.”

**A change that's `done` doesn't finish the item.** The [criteria](../work-management/work-items.md#criteria) have to hold, as after a merge. A verification looks at the target itself, after the last change of the item. The check of an attempt can be the evidence. It comes from a program, and not from whoever did the work.

## Open questions

1. **How long can an attempt run?** Some wait for days until nothing uses the old part any more. The proposal is any time, as long as the check has an end.
2. **Which type does a work item have if it only needs changes?** The proposal is `Chore`. Its meaning then also covers what runs, and not only code and tools.
3. **Is the third failed attempt the right limit?** That's a guess. It's the same number as for launches.
