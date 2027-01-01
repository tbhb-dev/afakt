---
type: Architecture
title: Work and requirements
description: How work items connect to needs, requirements, and systems, and what shows that a result is right. Covers systems, criteria that refer to a requirement, verifications, and validations.
x-afakt-id: 01maxfddcwfrnvtqgfqnx6kg7v
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T04:39:00Z"
tags: [afakt, work-management, requirements, architecture]
sidebar: {order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Work and requirements

A requirement says what a product must do for as long as the product exists. [Work items](work-items.md) are over at some point. Because of that, the two are separate records, and a work item refers to a requirement instead of repeating it.

This page is a proposal, except for the [settled points](index.md#settled-points). [Requirements management](../../../processes/requirements-management/index.md) describes how people and agents write needs and requirements. They're in the [knowledge base](../project-management/products.md#knowledge-bases) of the product. A project can also do without one, and its work items then have only criteria of their own.

## The links

![A goal serves a need, and a requirement derives from the same need. The goal has a work item as its child, with a criterion that refers to the requirement. Both the work item and the requirement are about a system, which is part of a product. Each verification shows whether the product meets the requirement or the criterion. Validations judge the goal. A box for the product's knowledge base has the need, the requirement, and the system in it.](./requirements.d2)

Everything in the knowledge base is a file in a repository, and afakt keeps the rest.

| From | To | Meaning | Number |
| --- | --- | --- | --- |
| Work item | Need | The result serves this need | Any |
| Work item | Product | The item is about this product | Any |
| Work item | System | The item is about this part of the product | Any |
| Criterion | Requirement | The item is `Done` only if the product meets it | 0 or 1 |
| Requirement | Need or constraint | Where the requirement comes from | 1 or more |
| Requirement | System | What has to meet it | 1 |
| System | Product | The system is one part of how it's built | 1 |
| System | System | The bigger part that contains it | 0 or 1 |
| Verification | Requirement, criterion, end condition of an incident, or explanation of a problem | One attempt to show that it's met, or that it's right | 1 |
| Validation | Goal | One judgment of the result | 1 |

## Systems

The systems of a [product](../project-management/products.md) are how it's built. A **system** can be a service or a command, for example. Each one can have requirements. Systems contain other systems, with one at the top that contains them all. Each product has its own inventory of them, and [afakt's](/knowledge/engineering/systems/) is an example.

A work item links to the systems that it's about. The link helps in both directions:

- **Each system shows its open work,** including the work on every system inside it.
- **An agent starts with the right records.** In each launch, it gets the requirements and the known faults of the systems behind its work item.

Some rules for these links:

- **The smallest system that fits is the right one.** A change to two of them has a link to each.
- **A requirement brings its system along, and a system its product.** If a criterion refers to a requirement, nobody has to add these two links.
- **An item can have a product without a system.** That's normal for a new product, or for a goal about the whole product.
- **A pull has the systems of its work items.** It doesn't have links of its own, so a pull without an item has none.
- **A new system has no record yet.** Until a pull adds one, the item links to the system around it.
- **Verdicts still count after a change to these links.** The criteria are the same as before.

Work items have no labels for the areas of a product, because systems do that job.

## From an intent to a requirement

An [intent](work-items.md#intent) belongs to one piece of work. Needs are more lasting, because they say what a person or an agent has to be able to do, whatever the work is. Often there's one already that fits the intent. Otherwise, somebody writes a new one.

Needs and requirements are files in a repository, so they change through [pulls](pulls.md). The first pull of a work item can add a requirement, and the next one the code for it. In the review of that first pull, somebody also judges whether the new text fits the intent.

The files never say whether the product meets a requirement. That changes with each commit, so afakt works it out and keeps the answer.

## Criteria that refer to a requirement

A criterion either refers to a requirement or has a statement of its own:

- **It refers to a requirement** if the product still has to do this after the item is `Done`.
- **It has its own statement** if it only matters for this item, such as “nothing reads the old table any more.”

Each approved requirement lists the verifications that it expects. The criterion holds when each one has passed for the requirement's current text. To find it, the criterion has the requirement's ID and repository.

## Verifications

A **verification** is one attempt to show that the product meets a requirement or a criterion. It compares the product with what somebody wrote down.

| Part | Meaning |
| --- | --- |
| Subject | A criterion, one of the verifications that a requirement expects, the [end condition](../incident-management/incidents.md#end-condition) of an incident, or the [explanation](../problem-management/causes.md#explanations) of a problem. It's always one version |
| Object | What it looked at, such as a commit, a release, what runs in an [environment](../change-management/environments.md#deployments), the [target of a change](../change-management/changes.md#work-items-of-a-change), the ending of a request for [a person's action](workflows/work-item/verification.md#a-persons-action), or the product in use over some time |
| Method | `test`, `inspection`, `analysis`, or `demonstration`, as in the requirement |
| Result | `Passed` or `Failed` |
| Evidence | The check, the measurement, or the text that shows it |
| Author | The program, agent, or person that gave the result. It's never whoever did the work |

A [check](reviews.md#checks) gives one result for a whole job. Each test in it that refers to a requirement gives a verification. A skipped test gives none.

- **Code counts after the merge.** Before that, a verification of a head only shows whether the change could work. To finish an item, it has to look at the result of a [merge](pulls.md#merges) that contains every merged pull of the item and of the items below it. If these are in two repositories, it looks at one commit from each. If they're for two or more [lines](../release-management/releases.md#lines) of releases, each line counts by itself. The criterion for a line then looks at a merge that contains the pulls for that line. After another merge there, afakt starts a new verification, even if the last one passed.
- **Missing isn't failed.** Without a verification, the item isn't `Done`, but nobody has to build anything again.
- **A new test has to fail without the change.** If it also passes on the commit before the merge, it doesn't show that the work made a difference.
- **A requirement can break later.** The old item stays `Done`, because its work was right at the time. afakt writes a new `Defect` that refers to the requirement and the commit. If somebody changes the text of the requirement later, and the product doesn't meet it, that's new work too.

## Validations

A **validation** is one judgment on whether the result is what somebody needed. Verifications can't answer that. When the requirements were wrong or incomplete, a product can pass every one of them and still be useless.

A validation compares a [goal](work-items.md#goals) with its intent and its needs, and doesn't look at the criteria. It comes last. The answer is a yes or a no, with the reason, the author, and the time. It's about one result and one version of the item.

**A yes doesn't count for a later result.** Suppose that somebody changes the goal, or that an item below it opens again or gets another merge. Then afakt withdraws an open question about the goal, and an earlier yes no longer counts. afakt asks again once the goal meets its other conditions.

An agent that validates a goal had no part in the work. It gets the intent, the needs, and a way to try the result.

- **A goal without a parent needs one from a person.** An agent looks at the evidence first and recommends an answer. The person's yes counts even if they did some of the work.
- **A goal inside another goal gets one from an agent.** The agent can also leave the answer to a person with a [question](questions.md), and the goal then waits for it.
- **Other work items don't need one.** Their [conditions](work-items.md#conditions-for-done) are the criteria, the children, the pulls, the changes, and the blockers.
- **After a negative one, the goal isn't `Done`.** Somebody first corrects what was wrong, such as a criterion or a requirement. Often, the goal then gets another child. afakt asks for the next validation only after the goal or something below it has changed.

## Open questions

1. **Which form do the files need?** The proposal is to start with the form that afakt's own requirements have. Other forms can follow when a project needs one.
