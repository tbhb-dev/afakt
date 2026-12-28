---
type: Architecture
title: Work items
description: The parts of a work item, and how afakt knows that it's done. Covers types, goals, intent, criteria, parents and children, plans, progress, and who has to act.
x-afakt-id: 01maxde6r0fgctecsnn8pp55pr
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T04:20:00Z"
tags: [afakt, work-management, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Work items

A **work item** describes one result that a project should deliver, and why. It belongs to one [project](../project-management/index.md). It doesn't belong to a repository, because an item can need changes in two of them or in none.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Parts of a work item

| Part | Meaning | Number |
| --- | --- | --- |
| [Type](#types) | The kind of result | 1 |
| Title | What's different at the end | 1 |
| Description | The facts that somebody needs for the work | 1 |
| [Intent](#intent) | What should be different, why, and where that comes from | 1, or the parent's |
| [Criteria](#criteria) | Statements that show when the item is `done` | 1 or more |
| [Parent](#parents-and-children) | The bigger item that this one is part of | 0 or 1 |
| [Products](../project-management/products.md) | What it's about. None if the work is only for the project itself | Any |
| [Systems](requirements.md#systems) | The parts of the product that it's about | Any |
| Blockers | Items that have to be over before [work on this one](#blockers) starts | Any |
| [Plan](#plan) | How to do it | 0 or 1 |
| [Pulls](pulls.md) | The changes to code | Any, and none for a goal |
| [Launches](launches.md#the-work-items-of-a-launch) | The agent runs that worked on it, or on something that belongs to it | Any |

An item can begin without an intent or criteria. It needs both before anybody can approve it.

## Types

| Type | Result |
| --- | --- |
| `goal` | An outcome that its children deliver together |
| `feature` | Somebody can do something new |
| `defect` | Something works again as promised |
| `chore` | The code or the tools are in better shape, and nothing changes for users |
| `research` | A report with the answer to a question |

## Goals

A **goal** is a work item for a result that takes more than one piece of work. Other tools have initiatives and epics for this. afakt has one type, because the place in the tree already shows the level.

- **Its criteria are about the outcome,** such as the time that tests take. They can fail even though all its children are `done`.
- **It has no pulls.** Its children have them.
- **It can contain other goals,** to any depth.
- **Its parent is always another goal.** Otherwise, a big goal below a small `chore` could end without a person's sign-off.
- **An item doesn't need a goal above it.** A small fix can do without one.

Milestones and cycles aren't goals, because they group work by time and across the tree. afakt doesn't have them yet.

## Intent

The intent says what should be different, and why. Every approved work item leads back to one, which is either its own or the one of its nearest parent that has any. It isn't a record of its own.

**Intent can come from anywhere:** people, agents, incidents, a loop that looks for improvements, or any other automation. It links to its source, such as a message or a measurement. An item can have two or more sources, for example when users report what a check has already found.

A reviewer compares the item with that source and not only with its description, which an agent may have written. If no person asked for the work, the reviewer also judges whether the product needs it. The item then has to name the [need](requirements.md) or the target that it serves.

### Rights of each source

Another agent approves every item before work on it starts. For some sources, that's enough. For the others, the item [also waits for the operator](../../../../../../requirements/server/work-service/source-needs-a-yes.yaml):

| Source | Example | Needs a yes from the operator |
| --- | --- | --- |
| A person with access | Somebody asks for faster tests | No |
| An agent that works with that person | While they talk, it notices a second cause | No |
| A goal or an approved plan | The plan splits a goal into three items | No |
| An incident, a problem, or a failed check on a target branch | A release deletes files | No, if the work makes the product do again what it did before |
| A missed target | Half of all requests take longer than promised | No, unless the target itself should change |
| Work that got stuck | The same step has failed in five launches | No, unless an agent would get more rights |
| A new version of a dependency | A library has a security fix | Only for a major update |
| A program or an agent that looks for improvements | A daily run finds the same code in three places | Yes, until this source has proved itself |
| A stranger | An issue in a public repository | A person with access [accepts it](../project-management/integrations.md#edits-from-outside) |

**afakt checks the source that an item names.** An incident that's over doesn't count, and neither does one from another project. Otherwise, an agent could get around the yes with a link to any incident.

**A new source starts with “yes”.** The operator can change that for each source in a project, and take it back at any time. To help with that, afakt counts the approved items of each source, and how often they were `done` in the end.

## Criteria

A criterion is one statement that somebody can check, such as “half of all test runs end within ten minutes.” It also says how, with one of the methods of a [verification](requirements.md#verifications). Each criterion has an ID, and a new version after every change.

**A criterion holds when a verification of its current wording has passed.** That never comes from whoever did the work. When there are two or more, the one for the latest commit counts, and for the same commit, the one that began last.

**A changed criterion starts over.** Earlier evidence was about other words. That's also true for a verification that began before the change and ends after it.

**Nobody changes an item that's over.** Its intent, description, and criteria stay as they were. Whoever wants something else opens it again first.

A criterion can also [refer to a requirement](requirements.md#criteria-that-refer-to-a-requirement). Then it needs every verification that the requirement expects.

## Parents and children

Work items form a tree, and items of any type can have children. Only goals can have a goal as a child. A feature in three parts is still a feature. When an item turns out to be bigger than somebody expected, it gets children and keeps its ID, its links, and everything that has happened so far.

A parent has criteria of its own, so finished children alone don't finish it.

**An item that's over has no open work below it.** That leads to three rules:

- Before an item becomes `done` or `dropped`, somebody finishes each open child, or decides to drop or move it. Its open pulls have to merge or close first, or move to another item.
- When an item opens again, those above it open too, because their result is in doubt. If one of them is `dropped`, somebody first opens that one or moves the item.
- The same happens when an item that's over gets a new child or an open pull.

## Blockers

A blocker holds back the plan and the builds of an item, and also its end. It doesn't hold back a pull that exists already, because the item and its blocker can share one. **A dropped blocker doesn't hold anything back,** but if another item replaces it, that one becomes the blocker.

**Nothing can wait for itself.** A goal waits for its children, an item for its pulls and blockers, and a pull for other pulls. Harmless links can still form a circle together. For example, a child could wait for an item that itself waits for the goal above the child. afakt refuses the link that would close it. Moving an item is no exception.

## Conditions for done

afakt makes a [ready](#progress) item `done` as soon as it meets these conditions. Nothing else can do it.

1. Each criterion [holds](#criteria).
2. Its children are all `done` or `dropped`.
3. Its pulls are all `merged` or `closed`.
4. Its blockers are all over.
5. If it's a goal, its newest [validation](requirements.md#validations) is a yes.

A merged pull isn't on the list, and neither is a launch that ended well.

Dropping is different, because there's no result to judge. It takes a reason, and no open children.

**An item that's over can open again,** with a reason. After that, only new evidence counts, and a goal also needs a new validation. If other items wait for this one, they have to wait again.

## Plan

A plan describes how to do one work item. It covers the code that exists already, the place for new code, the steps, and a test for each criterion. A fix inside one package doesn't need a plan. A new package, dependency, or interface does.

The plan is a record of its own with versions, because it changes separately from the item. Each version says which version of the item it's for, and a [verdict](reviews.md#verdicts) counts for one version only.

## Progress

A work item doesn't repeat what its pulls already say. Suppose that it has one in review, while another is still a draft and two have merged. Is the item in review? For three of its pulls, that would be wrong. afakt works out the progress from the plan, the [launches](launches.md), the reviews, and the pulls instead. After the merge, the item also shows [where its result is](../release-management/releases.md#work-items-and-releases): the channels that offer it, and the environments where it runs. The item stores only what isn't recorded anywhere else:

| State | Meaning |
| --- | --- |
| `open` | The project should deliver it, and it isn't over |
| `done` | The item meets [the conditions](#conditions-for-done) |
| `dropped` | Nobody is going to do it. The item says why, and names the one that replaces it, if there is one |

**Ready isn't a state,** because it follows from the verdicts. An open item is ready when somebody else has [approved](reviews.md#verdicts) its current intent, description, and criteria. Work can start then. After a change to one of these, even a small one, the item needs another approval before anything new starts.

**Paused isn't one either.** A [pause](waiting.md#pauses) holds back the work on an item, which is still `open`.

**What an item [waits for](waiting.md) follows from the records too.** One answer covers people, reviews, checks, launches, and other work.

## Open questions

1. **How does a person say what comes first?** Work items don't have a priority yet. One way is a value on each item, and another is one order for the whole project.
2. **Are these the right types?** The trial covers only `goal`, and the others are proposals.
3. **Can a goal have a plan?** The proposal is yes. Its plan describes the children and their order.
4. **What's the short name of an item?** People need something to say and type. `AF-12` would have a prefix from the project and a number.
