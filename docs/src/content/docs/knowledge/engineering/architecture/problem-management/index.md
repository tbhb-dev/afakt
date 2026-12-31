---
type: Index
title: Problem management
description: How afakt gets from failures that keep happening to evidence that their cause no longer exists. Compares problems with incidents, faults, and defects, with an example from start to end. For people and agents who build afakt.
status: draft
updated: "2026-12-28"
tags: [afakt, problem-management, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Problem management

A **problem** is what's behind failures that have happened or could happen, whether that's one cause or more. It isn't over when the product works again. By then, often nobody knows why it failed. It goes on until evidence shows that the cause no longer exists, or until somebody decides to live with it.

These pages describe a planned design without any code yet. It's the same for every product that the factory makes, and a proposal except for the [settled points](#settled-points).

## Problems and similar records

| Record | Question | Over when | Example with a full disk |
| --- | --- | --- | --- |
| [Incident](../incident-management/index.md) | What doesn't work for the users now? | It works again | The service can't save anything |
| Problem | Why did it fail, and what keeps that from happening again? | Evidence shows that the cause no longer exists | The disk fills up, and nobody knows with what |
| [Fault](../fdir/index.md) | Which condition does the product have to handle? | Often never | A disk can be full. The service then says so, and doesn't lose anything |
| [Defect](../work-management/work-items.md#types) | What does somebody have to put right? | Its criteria hold | Old images stay on the disk forever |

- **A problem should end, and a fault stays.** After somebody has found what fills the disk, something else can still fill it. The product has to handle that either way, and its fault page says how.
- **A known cause needs only a work item.** Before that, or when the fix didn't help, there's a problem.
- **A known error isn't a record of its own.** FitSM, a standard for service management, uses the term for a [problem that isn't solved, but has a workaround](https://doi.org/10.5281/zenodo.17816438). Here, that's a problem with a [workaround](problems.md#workaround).

## Why it isn't a work item

A work item says what should be different. But a problem says what's true, even if nobody works on it. They also differ in these points:

- **How it starts:** nobody can work on an item before it has an [intent and approved criteria](../work-management/work-items.md#parts-of-a-work-item). A problem starts when nobody knows what to do.
- **How it ends:** an item is `Done` or `Dropped`. A problem can also still exist, because somebody has decided to live with it.
- **What happens if it comes back:** when an item opens again, [those above it open too](../work-management/work-items.md#parents-and-children). One new failure could then open a goal that the operator signed off long ago.

A problem leads to work items, and these have the criteria and the plans.

## The model in one picture

![A problem has cases, which are incidents or failed launches, checks, and merges. Some problems refer to faults in the knowledge base of the product. A workaround helps with the next incident. Its explanation says what the causes are, and has a review, which gets a verdict. That leads to work items, and these to pulls and changes. A verification shows whether the causes still exist. The boxes of incidents, failures, faults, reviews, verdicts, work items, pulls, changes, and verifications have dashed lines, because other pages describe them.](./model.d2)

Other pages describe the records with dashed lines.

- **Each failure that belongs to the problem is a [case](problems.md#cases).** Most cases are incidents. A test that fails by chance is one too.
- **A program [opens a problem](problems.md#when-afakt-opens-a-problem), and an agent [looks into it](causes.md) later.** Opening one costs nearly nothing. Most investigations wait for the second case.
- **Until then, a [workaround](problems.md#workaround) says what to do.** Whoever handles the next incident gets it at once.
- **An [explanation](causes.md#explanations) has the causes, with evidence.** Nearly always, there's more than one. Another agent tries to refute it before anybody relies on it.
- **Work items remove the causes.** Even when they're `Done`, the problem isn't `solved` until the [watch](problems.md#the-watch) is over.
- **Silence is evidence only if it lasted long enough.** How long depends on how often the failure came before.
- **Somebody can [accept](problems.md#acceptance) a problem and live with it.** If it can do serious harm, only the operator can do that.

## An example

1. A service can't save anything, because its disk is full. The responder has the unused images deleted, and the service works again. Nobody knows what filled the disk, so afakt opens a problem. This incident is its first case, and these steps become the workaround.
2. A week later, a new release of the same service doesn't start, and its users get only errors. Again, the responder goes back to the earlier one. That looks like something else, so there's a second problem.
3. When one environment has a second open problem, an agent looks at both. It starts with the logs and the measurements. The database could fill the disk, and so could log files or old images. For each, the agent writes down what would rule it out.
4. The log files have a limit, and the database hasn't grown. In a test environment, ten deployments leave ten more images. That fits the second failure too, because the new image was bigger than the free space on the disk.
5. Another agent tries to refute this, and can't. It approves the explanation. Now the second problem ends as a duplicate, and its incident moves to the first.
6. From the explanation, afakt makes a work item that deletes old images after each deployment. Another warns before the disk is full, which helps the next time. Only the first has to be `Done` before the problem can end.
7. Now the fix is `Done` and deployed. Before it, there seemed to be a failure each week. That makes a watch of three weeks. In that time, the number of images stays the same after every deployment.
8. The problem is `solved`. If the disk is full again a month later, it opens again, with everything that afakt already knows.

## afakt's own requirements

These drafts have the promises that matter most:

- [An unknown cause gets a problem](../../../../../../requirements/server/work-service/problem-for-unknown-cause.yaml)
- [Evidence ends a problem](../../../../../../requirements/server/work-service/solved-by-evidence.yaml)
- [A failure despite the fix opens it again](../../../../../../requirements/server/work-service/failure-despite-fix.yaml)
- [The operator accepts severe problems](../../../../../../requirements/server/work-service/accept-severe-problem.yaml)

## Settled points

Decisions exist only for these points. Treat everything else on these pages as a proposal.

- Incidents and problems each have a design of their own, and they link to each other.
- The model is for every product that afakt builds. afakt is only one of them.
- The [settled points of work management](../work-management/index.md#settled-points) hold here too.

## Names

- **Cause** has no “root” in front of it, because there's seldom only one.
- **Failure** is the everyday word for something that went wrong. It becomes a case once it belongs to a problem.
- **Explanation** is the record that says why. It isn't called a finding, because [reviewers write those](../work-management/reviews.md#verdicts).
- **Fault manager** is the part of afakt's server that [looks for a common cause](../fdir/responses.md#finding-a-common-cause) within seconds. It follows links that somebody has written down. Problem management takes days, and finds new ones.

## Later

- **A regular search for patterns.** An agent could go through all incidents of a month and look for a common cause where no program sees one.
- **Measures,** such as the share of problems that open again, and the time until somebody knows the cause.
