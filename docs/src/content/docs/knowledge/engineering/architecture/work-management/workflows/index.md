---
type: Index
title: Workflows of work management
description: How Temporal workflows take work from an open item to a finished one, and who starts which workflow.
status: draft
updated: "2026-12-29"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of work management

The [work model](../index.md) says which records there are. These pages say what moves them. For that, afakt has six workflows in Temporal. They give work to agents, and wait for people and programs. After each result, they take the next step. None of it has code yet. Everything on these pages is a proposal, with one exception: a workflow [creates agents and never launches](agents.md#agents-and-their-launches).

| Workflow | One run takes care of | It ends when |
| --- | --- | --- |
| [Work item](work-item/index.md) | One item that isn't a goal | The item is `Done` or `Dropped` |
| [Goal](goal/index.md) | One goal, with its children in view | The goal is `Done` or `Dropped` |
| [Build](build/index.md) | One attempt at the code for an item or a request, or at the fix of a pull | There's a head, or a reason why not |
| [Pull](pull/index.md) | One pull | It's `Closed`, or `Merged` and judged, or somebody has removed its integration |
| [Review](review/index.md) | One version of something | It has a verdict, or the version is out of date |
| [Question](question/index.md) | One question | It has an answer, or nobody needs one any more |

A merge is a step of the pull workflow, and a [pause](common-rules.md#pauses-stops-and-cancellation) is something that each workflow obeys. Neither has a workflow of its own.

These pages have the rest:

- [Common rules](common-rules.md)
- [Agents](agents.md)
- [Common faults](faults.md)
- [Earlier workflows](earlier-workflows.md)
- [Gaps in the model](gaps.md)

## Who starts what

![The work service starts the workflows for work items, goals, pulls, and questions. A build starts from the work item workflow for each new pull, from the pull workflow for each fix, and from the work service if somebody asks for one without a work item. Reviews of an item and its plan come from the work item workflow, those of a goal and its plan from the goal workflow, and those of a head from the pull workflow. On the forge, the build workflow opens the pull, and the pull workflow allows the merge. Dashed lines mark the work service and the forge, because they aren't workflows.](./starts.d2)

Each kind of start has one starter, and no other workflow does it:

| Start | Only starter | When |
| --- | --- | --- |
| Work item or goal workflow | The work service | An item opens, also when it opens again |
| Pull workflow | The work service | A pull is there, whether the build workflow opened it or somebody on the forge did. Also when the approval of a merged one stops counting, and a release waits for it (proposed). None starts after somebody has removed its integration |
| Question workflow | The work service | An agent or a workflow asks, or an answered question gets another answer |
| Review of a work item or its plan | The work item workflow | A version needs a verdict |
| Review of a goal or its plan | The goal workflow | A version needs a verdict |
| Review of a head | The pull workflow | The head has passed its checks, or has merged and lacks an approval that counts |
| Build of the kind `Build` or `Research` | The work item workflow | An approved item needs a pull that it doesn't have, or a report |
| Build [without a work item](build/index.md#a-build-without-a-work-item) | The work service | A person asks for it |
| Build of the kind `Fix` | The pull workflow | A verdict, a check, or a merge calls for one, and the pull [doesn't belong to an attempt](pull/index.md#pulls-of-an-attempt) |
| Work of the kind `Write`, `Plan`, or `Verify` | The workflow of the item, or of the goal | Its page says when |
| Work of the kind `Validate` | The goal workflow | Everything else about the goal holds |
| Work of the kind `Build`, `Fix`, or `Research` | The build workflow | Once for each build, and once more to repair a draft |
| Work of the kind `Review` | The review workflow | An agent has to judge |
| Merge | The forge | The rules of the target branch allow it |

Reviews of changes, problems, and releases come from the workflows of [change](../../change-management/workflows/index.md), [problem](../../problem-management/workflows/index.md), and [release management](../../release-management/workflows/index.md). The review of a containment comes from the [incident workflow](../../incident-management/workflows/incident/index.md), which also checks whether an incident is over.

**In these cases, two starters could meet:**

- **An open pull belongs to the pull workflow.** While an item has one for a target branch, the work item workflow doesn't start a build there.
- **An open child belongs to its own workflow.** The one above only watches it.

### A failed check on a target branch

A check can fail on a target branch when no pull is open, so no pull workflow could answer for it. The work service does that (proposed), when it sees the result and at each look at everything open:

| The records say | What the work service does |
| --- | --- |
| A check has failed on the newest commit of a target branch, and nobody has repeated it there | Records one repeat for this commit and this check. The [write workflow](../../project-management/workflows/write/index.md) sends it to the forge |
| The repeat has passed | Reports the failure to problem management, with [`AddCase`](../../problem-management/workflows/index.md#the-first-case) |
| The repeat has failed too, or the forge refuses it, and the check hasn't passed on a newer commit | Writes a `Defect` with this check as its [origin](../origins.md#rights-of-each-origin), unless there's an open one for the same check and branch. The item then gets its workflow like any other |

**Each step is one transaction,** and looks for the repeat or the `Defect` first. There's never a second repeat for the same commit and check. The pull workflow repeats only the checks of its own head. It [holds its merge back](pull/merges.md#conditions-for-the-merge) until the target branch passes.

## Open questions

1. **Should a new run of a workflow use the result of a launch that the failed run had started?** [Agent execution](../../agents/execution.md#a-failed-calling-workflow) says no for the first version. The new run waits for the end of that launch, and then gives the same agent the work again. The agent still has its workspace, and people can read the first result. If this happens often, using that result would save the second launch.
2. **Does a review wait for the checks?** The proposal is yes. An agent then never judges a head that a program would refuse, but each pull takes longer by the time of its checks.
3. **Does somebody else write an item or a plan after two refusals?** The proposal is no, unlike for a maker. These texts are short, and the next refusal leads to a question anyway.
