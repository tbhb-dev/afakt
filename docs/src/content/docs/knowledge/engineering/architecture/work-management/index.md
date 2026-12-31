---
type: Index
title: Work management
description: The domain model for work items, plans, pulls, merges, reviews, and questions, the links between them, and what agents do with them. For people and agents who build afakt.
status: draft
updated: "2026-12-29"
tags: [afakt, work-management, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Work management

These pages define what afakt knows about work, from the intent to the code that delivers it. They describe a planned design without any code yet. The domain model comes first, and storage, routes, commands, and screens follow from it.

The execution layer doesn't know this model. It runs [agents](../../../terms/agent.md), whatever they work on, and work management calls the same API as everybody else to create them.

## The model in one picture

![Projects have products, work items, repositories, and integrations. A work item can have a plan and can wait for a question, which gets an answer. Work items connect to any number of pulls, and pulls to any number of work items. Each integration lists its repositories, and refers to one connection of a forge provider. A work item is about products and their systems, and its criteria can refer to requirements. Systems and requirements are in the knowledge base of the product. Each pull belongs to one repository and has one head at a time. A build belongs to one repository too. It's for at most one work item, and opens or fixes a pull. Reviews ask about work items, plans, and heads, and each review gets a verdict. Checks run on a commit of a repository. A merge brings a head into the target branch. The boxes of repositories, pulls, heads, checks, and merges have dashed lines, because they come from the forge through an integration.](./model.d2)

Dashed boxes come from the forge, through an [integration](../project-management/integrations.md). The [knowledge base](../project-management/products.md#knowledge-bases) consists of files in a repository.

[Agents](agents.md) aren't in this picture, because a line would go from them to nearly every box. The next one has them in the middle, by kind of work. On the left is what an agent works on, and on the right is what it leaves.

![Each kind of work, with its subject on the left and its result on the right. In the middle are the agents, by kind of work. Their work on an item leaves a version of the plan, a report, or a head. A build without an item leaves a head too. The fix of a pull is a new head or an answer to each finding. A review gets its verdict, and a criterion its verification. For a goal, the results are work items or a validation. Questions can come from every kind.](./agents.d2)

- **A [work item](work-items.md) describes one result that a project should deliver.** It includes the criteria that show when it's `Done`.
- **Its [intent](work-items.md#intent) says why, and links to its [origin](origins.md).** A person, an agent, an incident, or an automation can start work.
- **A [goal](work-items.md#goals) is a work item that its children deliver.** Initiatives and epics are goals.
- **A [plan](work-items.md#plan) describes how to do it.** Small work items don't need one.
- **A [pull](pulls.md) proposes a change to the code of one repository.** On GitHub, that's a pull request.
- **Work items and pulls connect freely.** Either can have any number of the other, or none. Only goals never have pulls.
- **A [build](workflows/build/index.md) is one attempt at the code.** It's for a work item or for the fix of a pull. A person can also ask for one without a work item.
- **A [question](questions.md) goes to a person, and gets an [answer](questions.md#answers).** Work items can wait for it.
- **A [review](reviews.md) is the request to judge one version, and gets a [verdict](reviews.md#verdicts).** After a push, the old verdicts and [checks](reviews.md#checks) no longer count.
- **An [agent](agents.md) works on one record at a time and leaves others.** Often, that's a work item, but it can also be a pull that needs a fix or a review that needs a verdict. Each run of the agent is a launch, and afakt links the launch to each record that it worked on.
- **What an item or a pull [waits for](waiting.md) follows from all these records.** afakt says who has to act, and since when.
- **A [merge](pulls.md#merges) is one attempt to bring a head into the target branch.** It can fail, and a later one can succeed.
- **A merge never finishes a work item.** Its criteria have to hold, and [verifications](requirements.md#verifications) show whether they do.
- **A [product](../project-management/products.md) is what a project makes and keeps.** Its [systems](requirements.md#systems) are how it's built.
- **Work items link to the products and systems that they're about.** Each of these then shows its open work.
- **A [requirement](requirements.md) still counts after the work is over.** Criteria can refer to one, and the item is `Done` only if the product meets it.

## An example

Somebody says that tests take too long, and that they want the results within ten minutes.

1. That becomes a work item of the type `Goal`. Its intent links to what the person said. The criterion is that half of all test runs end within ten minutes.
2. An agent splits the work into three children. One reuses more results, another skips tests that a change can't break, and the last one deletes needless tests.
3. The first child is big enough for a plan, which somebody else reviews. It takes two pulls in two repositories. One of these also helps the second child, and belongs to both.
4. The first merge fails, because a test breaks in the merge queue. A new head fixes that, and the second attempt succeeds. After the other merges, the criteria of every child hold, and all three are `Done`.
5. The goal isn't. Its criterion is about the time, and half of the runs still take over 14 minutes. Somebody adds a fourth child.

In the meantime, a bot opens a pull that updates a dependency. It has no work item, and doesn't need one.

## Steps and records

A big change goes through these steps, and somebody checks each result before the next step starts. Small ones skip the plan.

| Step | Reads | Writes |
| --- | --- | --- |
| Write the item | The origin of the intent, and the needs | An open work item |
| Check it | A review of the work item | A verdict on this version. After an approval, the item is ready |
| Plan | The work item and its requirements | A version of the plan |
| Check the plan | A review of the plan, and the criteria | A verdict on this version |
| Build | The work item and the plan, or the request without an item | A head, and a pull for the first one |
| Check the head | A review of the head, the work item, and the plan, or the request without an item | Checks and a verdict |
| Fix | Findings, and checks that failed | A new head, which needs new checks and a new review |
| Merge | The verdicts and checks of the head | A merge |
| Verify | The result of the merges and the changes, and the criteria | Verifications |
| Judge a goal | The intent, and the result in use | A validation |
| Finish | The verifications, the children, the pulls, the changes, the blockers, and the validation of a goal | The state `Done` |

Planned [workflows](workflows/index.md) take the work from step to step. At any step, an agent that can't go on writes a question. That also happens when something needs a fix for the third time, whether because of a verdict, a check, or a merge.

## Parts of every record

| Part | Meaning |
| --- | --- |
| ID | Never changes, even when the title does |
| Project | The one that it belongs to |
| Source | Where it began: in afakt or in an outside system. Has the author, the time, a link to an original outside, and the [session](../../../terms/agent-session.md) if it began in one. Never changes |
| [External records](../project-management/integrations.md#external-records) | What stands for it in outside systems |
| [History](history.md) | Each change, with who made it, when, and why |
| Revision | A number that goes up with each change, also with one to a part, such as a new head or a pause |
| Comments | What people and agents said about it. Each has its text, the account that wrote it, its times, who edited it, a mark if somebody deleted it, and its external record |

**A comment never decides anything.** Answers, verdicts, and verifications do that, and each is a record of its own. A program then never has to guess whether a friendly comment was an approval.

afakt fills in the author from its own records. It doesn't believe what an agent writes about itself. For what comes from outside, the author is the [outside account](../project-management/integrations.md#parts-of-an-integration), because afakt has no records of people before they sign in.

## Who keeps the record

afakt stores the whole model in its own database. For some parts, the forge has the last word, and afakt's record is a copy. [Integrations](../project-management/integrations.md) sync records with outside systems, and this table shows how that starts.

| Part | Last word |
| --- | --- |
| Projects, products, work items, criteria, plans, questions, answers, and requests | afakt |
| The link between a pull and a work item | afakt |
| What each launch worked on, and what it left | afakt |
| Verifications and validations | afakt |
| Needs, constraints, requirements, and systems | Files in a repository |
| Reviews, and the verdicts that somebody gives in afakt | afakt |
| The verdicts and checks that allowed a merge | afakt |
| Repositories, pulls, heads, merges, and the merge queue | The forge. afakt reads it again before it acts |
| Checks, and verdicts that somebody gives on the forge | The forge |

## afakt's own requirements

The model is the same for every product that afakt builds. afakt is one of them, and its own knowledge base says what it has to do for this model.

In the server, the work service has the records of this model and says what happens next. The integration service syncs them. Each has [requirements](/knowledge/engineering/requirements/) of its own, which are drafts. They come from the [needs](/knowledge/product/needs/) of the operator, and one of these needs is new: to keep the forges and trackers that they already use.

Some requirements exist because of GitHub, and they link to the [constraint](/knowledge/engineering/constraints/) behind them. [Faults and alarms](faults.md) has what can go wrong.

## Settled points

Decisions exist only for the points in this list. Treat everything else on these pages as a proposal.

- The names of the entities are work item and pull.
- Intent can come from any origin, and not only from people.
- A loop that looks for improvements has a limit. What it can start alone depends on the risk.
- Every record links to where it began.
- Every record of project management and work management has [version history](history.md).
- afakt has the whole model in its own database, including what comes from a forge. The model doesn't depend on GitHub, and a project can use two or more forges and issue trackers at once. afakt gets events from them.
- Work can go across repositories and integrations. One work item can have pulls in any repository of its project.
- GitHub is the only forge at the start.
- A caller creates a task or conversation. The server creates its agent and records the agent's launches.
- An agent can work on a work item. It can also work on what belongs to one, such as a pull or a review.
- A review has a verdict, and a question has an answer.
- A product has a record of its own. Its systems are how it's built, and more can belong to it later.
- Work items link to systems. These are the ones in the inventory of the product.
- Each product that afakt builds has its own knowledge base, with its needs, requirements, systems, and everything else. afakt's is one of them.
- A question is a record of its own. When a project uses GitHub for its work, questions can be issues there, and so can work items.
- A [project](../project-management/index.md) is the container for work items and much else.
- Initiatives and epics are work items of the type `Goal`. That's a trial, and use can change it.
- A person signs off each goal that has no parent. Agents can do that for the goals below it, and ask a person when they want their view.
- Big changes go from the intent to a work item, then to a plan, the build, the review, and the merge. Somebody checks the result of each step before the next one starts.

## Names

- **Work item.** An issue is a record on GitHub.
- **Pull** means the record in afakt, and pull request the one on GitHub. Downloading an image is always an image pull, as in the route `/image-pulls`.
- **Head** is the commit that a pull proposes. It isn't called a revision, because `revision` counts the changes to a record in afakt's API.
- **Plan** describes how to do one work item, and never the order of the items in a project.
- **System** means one part of how a product works inside. GitHub and other services that an integration connects to are always outside systems.
- **Change** is a [record of its own](../change-management/index.md), for work that alters something outside a repository. For code, it's called a pull.

## Later

- **Faults that lead to work.** A [fault](../fdir/index.md) could open a `Defect` by itself.
