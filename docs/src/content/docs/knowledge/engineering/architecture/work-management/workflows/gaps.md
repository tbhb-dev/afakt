---
type: Architecture
title: Gaps in the model behind the work management workflows
description: What the workflows of work management still need from the work model and the design of agents.
x-afakt-id: 01mb12wmsjfefb46z9bpry70a6
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Gaps in the model, order: 15}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Gaps in the model behind the work management workflows

This page says what the [workflows of work management](index.md) still need from other designs.

## Gaps in the model

The workflows need more than the model has today. Each is a proposal, with its reason on the page.

| Gap | Proposal |
| --- | --- |
| Who says whether an item [needs a plan](work-item/plans.md#items-without-a-plan)? | The item says it, and its reviewer agrees or not |
| How does afakt know [which pulls a plan leads to](work-item/plans.md#pulls-of-a-plan)? | The plan lists them, each with an estimate of its size |
| How does it know [which changes a plan leads to](work-item/plans.md#changes-of-a-plan)? | The plan lists them too. Each pull and each change has an ID that later versions keep |
| Who says whether [a person has to do something](work-item/verification.md#a-persons-action) in place of a build? | The item says it, and its reviewer agrees or not |
| Who answers for a [failed check on a target branch](index.md#a-failed-check-on-a-target-branch)? | The work service, with one repeat for each commit and check |
| Which kind of work completes an item [without an intent or criteria](work-item/index.md#states)? | `Write`, as after a review that asked for changes |
| Where are the [number and the end of an attempt](common-rules.md#numbers-for-attempts)? | In the link between the launch and its record |
| Where does the next workflow find [the maker](agents.md#who-gets-the-work)? | The item has a field for the agent of each kind of work, and for `Build` one for each target branch. The pull has one for its maker. Next to the agent is the version of the plan that it started with |
| Who asks for a merge if [the forge merges by itself](pull/merges.md#merges-by-the-forge)? | Nobody. afakt's check on the head says that the pull may merge, and covers blockers and pauses too |
| Does a stop of everything reach [an approved pull outside the queue](pull/faults.md#pauses-and-stops)? | Yes. afakt takes back its check on every open pull |
| When does the [clock of a verdict](pull/index.md#states) start? | When the checks have passed, because the review waits for them |
| What does a person see of a question while afakt [looks for an earlier answer](question/index.md#states)? | Nothing. The question gets a time when afakt sent it, and isn't in their list before that |

### Gaps in the design of agents

These pages also need something from the design of agents:

| Gap | Proposal |
| --- | --- |
| How does a maker get [the start commit of its next work](build/maker.md#the-maker)? | `Send` takes the commit. Before the launch, afakt brings it into the workspace |
| What's left [after a lost workload](agents.md#after-a-failed-launch)? | At least the workspace, the optional output disk, and the conversation as of the last stored copy. Somebody has to test it |
