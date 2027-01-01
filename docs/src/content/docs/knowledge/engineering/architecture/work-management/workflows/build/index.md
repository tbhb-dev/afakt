---
type: Architecture
title: Build workflow
description: How one attempt turns an agent's work into a signed commit on a pull, with or without a work item. Covers the record of a build, and the kinds, states, and results of the workflow.
x-afakt-id: 01mazymnndeb8828bamt53en7m
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/work-service/build-branch-moved.yaml
    - ../../../../../../../../requirements/server/work-service/build-failed-hook.yaml
    - ../../../../../../../../requirements/server/work-service/build-strangers-pull.yaml
    - ../../../../../../../../requirements/server/work-service/build-too-big.yaml
    - ../../../../../../../../requirements/server/work-service/build-without-an-item.yaml
    - ../../../../../../../../requirements/server/work-service/no-unasked-build.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Build workflow

One run of this workflow is one attempt at the code for a work item or for a [request without one](#a-build-without-a-work-item), or at the fix of a pull. An agent writes the code and commits it. The workflow then checks what it left and pushes the commit. It also opens the pull, because [an agent never pushes](../../pulls.md#heads). [The build workflow](../../../workloads/snapshots.md#the-build-workflow) has the stages, with each one's workload and credentials. A decision gives the hooks and the push [a workload of their own each](../../../../../rfcs/0009-credential-brokering/signing.md#in-a-workflow), although nobody has built that. Other details of this workflow are proposals.

| | |
| --- | --- |
| Started by | The [work item workflow](../work-item/index.md) or the [pull workflow](../pull/index.md), as a child of theirs. For a [request without a work item](#a-build-without-a-work-item), the [work service](../index.md#who-starts-what) |
| ID | `build/BUILD`, with the ID of the [build's record](#the-record-of-a-build) |
| Ends | With one of the [results](#results). It doesn't wait for reviews, checks, or the merge |
| Starts | A launch of [the maker](maker.md#the-maker), another turn for each repair, and the one-off workloads [for the hooks and the push](../../../workloads/snapshots.md#the-build-workflow) |

These pages have the rest:

- [The maker](maker.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## Kinds

| Kind | Started by | Key | What the agent leaves |
| --- | --- | --- | --- |
| `Build` | Work item workflow | The item, the target branch, and the number | Commits for a new pull, and the pull's title and description |
| `Research` | Work item workflow | The item and the number | A report. It becomes a pull with one file. A short one becomes a comment on the item |
| `Build` or `Research` without a work item | Work service | From the caller | The same. A short report stays in the build's record |
| `Fix` | Pull workflow | The pull and the number | Commits for the same pull, or an answer to each finding |

The [number](../common-rules.md#numbers-for-attempts) says which attempt this is.

## The record of a build

Each build has a record. The starter writes it before the workflow begins, together with the key from the table. A second try with the same key finds the same record, and so the same workflow. No build starts twice that way.

| Part | Meaning | Number |
| --- | --- | --- |
| Kind | One of the [three kinds](#kinds) | 1 |
| Repository and target branch | Where the change goes. The project follows from the repository | 1 |
| Source branch | Where the build pushes | 1, or none for a report without a pull |
| Requester | The person who asked, or the workflow that started it | 1 |
| Request | What the person wrote about the change, word for word | 1 for a build without a work item that a person asked for, and otherwise none |
| Agent profile | What the [maker](maker.md#the-maker) may do, and on which provider | 1 |
| Work item | What it's for | 0 or 1 |
| Maker | The agent behind the code or the report | 1, once afakt has created it |
| Pull | The one that it opens or fixes | 0 or 1 |
| Result | One of the [results](#results), with its reason | 1, once it's over |

One pull can have more than one build, because each `Fix` is one too.

## A build without a work item

A person can [ask for a build directly](../../../../../../../../requirements/server/work-service/build-without-an-item.yaml). Suppose that somebody types “Sort the output of `afakt worker list` by name,” and picks a repository, the branch `main`, and an agent profile. This text goes to the agent in place of an item and a plan. At the end there's an open pull. From there, the [pull workflow](../pull/index.md) takes over, as for any other pull.

- **Only a person can ask,** or a program that acts for them, such as a script. The server [refuses it](../../../../../../../../requirements/server/work-service/no-unasked-build.yaml) from an agent, a loop, or any other automation. Those write a work item, so that the operator's [yes](../../origins.md#rights-of-each-origin) still counts.
- **Nobody reviews the request first,** unlike a work item. Later, the review of the pull compares the change with the person's own words.
- **The request stays in afakt.** On the forge, the pull's description says what changes and why, in the maker's words. It doesn't quote the request, because everybody can read a public repository.
- **For a work item, only its workflow starts builds.** Otherwise, two makers could work on one item without knowing it.

Nobody waits for such a build, so nothing starts another one after a failure. The record has the [result](#results), and whoever asked can look at it and ask again.

## States

![The build starts in Working, after the start commit and the inputs are fixed. When the maker's turn has ended, Checking looks at the results, and runs the checks and hooks. If the output, a check, or a hook failed, the build goes back to Working. When they pass, Pushing comes next. Without a new commit, the build ends as Explained if there are answers or a reason. A short report ends it as Delivered, and nothing usable as Failed. It ends as TooBig if the change stays over the size limit. If the branch has moved, the build is Outdated. A head for an open pull ends it as Delivered. For a first head, Opening makes the pull, and then it's Delivered too. Opening ends the build as Failed if the search for the source branch finds somebody else's pull with the same name. A dashed line leads from Failed to a box with the faults that can be behind it, such as a secret in a report.](./states.d2)

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | `MayStart` says yes | `Working` | Fixes the start commit and the version of each input, and gives the work to the maker |
| `Working` | The maker's turn has ended, and its [output](../../../workloads/input-output.md#output) isn't `Pending` | `Checking` | Checks the maker's [`results.json`](../../../workloads/input-output.md#output) and takes a snapshot. Then it runs the [checks and hooks](../../../workloads/snapshots.md#the-build-workflow) |
| `Checking` | The output, a check, or a hook failed | `Working` | Gives the same agent the reason as its next message, with `Send` |
| `Checking` | The checks and hooks pass | `Pushing` | Pushes the maker's commit |
| `Checking` | A `Fix` has no new commit, but an answer to each finding or a reason outside the pull | `Explained` | Stores the answers |
| `Checking` | A `Research` has no commit, but a [short report](#open-questions) | `Delivered` | Stores the report as a comment on the item, or in the build's record if there's no item |
| `Checking` | The change stays [over the limit for its size](maker.md#before-the-push) | `TooBig` | Keeps the patch with the launch, and pushes nothing |
| `Checking` | None of these | `Failed` | Stores the reason. [A launch that ends without its patch](../../../../faults/agent-result-incomplete.md) can end the workflow here, and so can [other faults](faults.md#faults) |
| `Pushing` | The source branch isn't where the build started | `Outdated` | Pushes nothing |
| `Pushing` | The pull exists | `Delivered` | Records the head with its launch |
| `Pushing` | It's the first head | `Opening` | Opens the pull |
| `Opening` | The pull is open | `Delivered` | Records the pull and its head, and links the build and its work item |
| `Opening` | The search for the source branch finds [somebody else's pull with the same name](faults.md#faults) | `Failed` | Refuses that pull |

## Results

This is what happens next if another workflow started the build:

| Result | What the starter does next |
| --- | --- |
| `Delivered` | Nothing more, if the pull has a new head. The pull workflow goes on. After a short report, the work item workflow has the criteria verified |
| `Explained` | The pull workflow opens another review with the answers, or repeats the check or the merge that failed for a reason outside |
| `TooBig` | The work item workflow goes back to the plan. For a `Fix`, the operator gets a question |
| `Outdated` | The pull workflow looks at the head that somebody else has pushed |
| `Failed` | The starter tries again with another build, and the same maker gets the work. The third failure in a row leads to a question. [Faults](faults.md#faults) can lead to this result |
| `Cancelled` | Interrupting the maker's conversation ends the current turn and gives the build this result. The interruption also pauses the work. After the pause, the starter begins another build |

An agent may also end with a question, because it can't go on without the answer. In that case, the build ends as `Failed` with a link to the question, and the starter waits. After the answer, the next build gives it to the same maker. This doesn't count as one of the three failures.

**Without a work item,** there's no starter to do any of this:

| Result | What the requester gets |
| --- | --- |
| `Delivered` | The pull, or the short report. The [pull workflow](../pull/index.md) goes on with the pull, and gives each `Fix` to the same maker |
| `TooBig` | The measured size and the limit. The patch stays with the launch. They can ask for a smaller part |
| `Failed`, `Outdated` | The reason, or the agent's question. They can ask again, with the answer in the new request |
| `Cancelled` | Nothing more. Interrupting the maker's conversation ends the turn, and the build ends as `Cancelled` |

## Open questions

1. **How short is a report that fits into a comment?** The proposal is 300 words.
