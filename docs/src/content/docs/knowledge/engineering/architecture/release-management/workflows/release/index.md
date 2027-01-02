---
type: Architecture
title: Release workflow
description: How afakt takes one release from its commits to its channels, with the states and moves of the workflow.
x-afakt-id: 01mb0e8bxqfb6syana1cjr5xey
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Release workflow

This workflow has one [release](../../releases.md) built and described, after a look at the proof for its commits. Then it offers the release to each channel, and a [publication workflow](../publication/index.md) brings it to each destination. If somebody withdraws the release, this workflow has it taken out again. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](../index.md#who-starts-what), while the release isn't [settled](../index.md#settled-releases) |
| ID | `release/RELEASE`, with the ID of the release's record and not its version |
| Ends | With the release settled: `released`, `withdrawn`, or `dropped` |
| Starts | Builds of its artifacts and agents for `notes`. It also starts reviews of the release, and one publication workflow for each destination |

The version, the line, and the commits are there from the beginning, and never change.

These pages have the rest:

- [Build and notes](build-and-notes.md)
- [Channels and withdrawals](channels.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![An open release starts in proving. Once its commits have their proof, building follows. If they need a repair, the release is dropped as soon as that has merged. After the build, describing follows, and after a second failed build, the release is dropped. With its notes, it goes to offering. A reviewer who asks for changes leads back to describing. After the third problem in a row or a question, describing leads to asking, and the answer leads back. If the version is wrong, the release is dropped. When nothing is missing, offering ends as released, or as dropped if no destination has the release. If somebody withdraws the release, withdrawing follows, also as the start of a later run. Once no destination offers the release, it's withdrawn. Dashed lines lead from dropped and withdrawn to a box for a fault that can be behind either, a pull that breaks something and doesn't say so.](./states.d2)

| State | What happens |
| --- | --- |
| `proving` | The [commits](build-and-notes.md#proof-for-the-commits) get their checks, and their pulls the missing verdicts |
| `building` | The build system makes the artifacts, their evidence, and the signatures |
| `describing` | A program or an agent writes the [notes](build-and-notes.md#notes) |
| `offering` | For each channel, the workflow gets [what's missing](channels.md#channels), and starts a publication workflow for each destination there |
| `withdrawing` | Each publication workflow takes the release out |
| `asking` | The operator has a question about how to go on |

The record of the release says `open` during the first three. It changes to `released` in the middle of `offering`, when the first destination has the release. In `withdrawing`, it's `withdrawn` already.

The diagram leaves out that somebody can [drop or withdraw](channels.md#drop-or-withdraw) the release in other states too. It also leaves out an undone withdrawal, the ways into the middle after a restart, and the end as `released` from `describing`. The table has them.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The release is `open`, and has no artifacts | `proving` | Runs `CheckCommits` |
| Start | It has artifacts, but no notes | `describing` | Writes the notes |
| Start | It has both, and isn't `withdrawn` | `offering` | Works out what each channel lacks |
| Start | It's `withdrawn` | `withdrawing` | The same as in the row for a withdrawal |
| `proving` | Each check has passed, and each pull [counts as judged](build-and-notes.md#proof-for-the-commits) | `building` | Runs `StartBuild` |
| `proving` | A check failed or a reviewer asked for changes, and the repair has merged | `dropped` | Runs `DropRelease`, which also opens the next release |
| `building` | The build has succeeded, and all evidence is there | `describing` | Runs `StoreArtifacts`, and writes the notes |
| `building` | The build failed for the first time | `building` | Runs `StartBuild` once more |
| `building` | It failed for the second time | `dropped` | Runs `DropRelease`, which also [writes a `Defect`](build-and-notes.md#a-failed-build) |
| `describing` | There are notes that `CheckNotes` accepts, or an answer to each finding | `offering` | Works out what each channel lacks |
| `describing` | The agent says that the [version is wrong](build-and-notes.md#a-wrong-version) | `dropped`, or `released` if a destination has the release | Opens the next release, and closes each channel that this one isn't in yet. Then it waits for the publications that run. [A fault](faults.md#faults) can end the workflow here |
| `describing` | For the third time in a row, a launch has failed, the notes weren't valid, or a reviewer has asked for changes | `asking` | Asks the operator. The question has the three reasons and a recommendation |
| `describing` | The agent can't go on without an answer | `asking` | Waits for the answer to the agent's question |
| `asking` | An answer is there | `describing` | Starts `notes` with the question and the answer. The count starts again |
| `offering` | A reviewer asks for changes | `describing` | Starts `notes` with the findings |
| `offering` | Somebody edits the notes | `offering` | The review of the old version and a question about it end as `Withdrawn`. The workflow gets new ones |
| `offering` | [Nothing is missing](../index.md#settled-releases), and a destination has the release | `released` | Ends |
| `offering` | Nothing is missing, and no destination has it | `dropped` | Runs `DropRelease`, with the newer release or the operator's no as the reason |
| `proving`, `building`, `describing`, `offering`, `asking` | Somebody drops the release while [no destination can have it](channels.md#drop-or-withdraw) | `dropped` | Cancels what runs, such as its build, and waits until that has stopped |
| `describing`, `offering`, `asking` | Somebody withdraws the release, and a destination has it or could have it | `withdrawing` | Starts each publication workflow that doesn't run, and then runs `OpenDefects`. Cancels its agent and its review |
| `withdrawing` | Each publication is `withdrawn` or `skipped`, or the operator has [left the release there](../publication/attempts.md#after-a-refusal). The items exist | `withdrawn` | Ends. [A fault](faults.md#faults) can end the workflow here |
| `withdrawing` | Somebody [undoes the withdrawal](channels.md#an-undone-withdrawal) | `offering` | Works out what each channel lacks. The release needs each verdict and yes again |

**A publication goes on while the release is back in `describing`.** That can happen if `beta` has the release already, and the reviewer for `stable` asks for changes. The conditions of `beta` still hold, and the artifacts are the same.

## Open questions

1. **Does an edit to the notes need another yes?** The proposal is yes. The notes are a part of what the operator agreed to, and an agent could otherwise change them afterward.
2. **Does the first try of a failed build show anywhere?** The proposal is only at the release. A build that often needs its second try is a case for a [problem](../../../problem-management/index.md).
