---
type: Index
title: Project management
description: The project as the container for repositories, work, agents, and secrets, with links to the architecture pages about each part. For people and agents who build afakt.
status: draft
updated: "2026-12-28"
tags: [afakt, project-management, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Project management

A **project** is the container for everything that belongs together. It has the repositories, the work items, the agent launches, and the secrets that they need. No two projects have the same name.

This page is a planned design, and a proposal except for the [settled points](../work-management/index.md#settled-points). The code covers only workspaces, workloads, secrets, and LLM profiles today.

## Parts of a project

| Part | In one project | Page |
| --- | --- | --- |
| Integrations with outside systems | Any number | [Integrations](integrations.md) |
| Repositories | Any number | [Pulls](../work-management/pulls.md#repositories) |
| Work items and their plans | Any number | [Work items](../work-management/work-items.md) |
| Pulls and their merges | Those of its repositories | [Pulls](../work-management/pulls.md) |
| Reviews and checks | Those of its work items, plans, and pulls | [Reviews and checks](../work-management/reviews.md) |
| Workloads, workspaces, and agent launches | Any number | [Workload architecture](../workloads/index.md) |
| Knowledge bases | One for each product, as files in a repository | [Knowledge bases](#knowledge-bases) |
| Secrets and LLM profiles | Any number | [Secrets architecture](../secrets/index.md) |

The [subject of an event](../08-crosscutting-concepts.md) contains the project, so a client can follow one project.

Workers don't belong to a project. They're the computers that run the workloads of all projects.

## Knowledge bases

A **knowledge base** says what a product is and what it has to do. It has the product's needs, constraints, requirements, [systems](../work-management/requirements.md#systems), faults, and alarms, and pages such as its architecture. These are files in a repository, so they change through [pulls](../work-management/pulls.md).

**Each product has its own.** You're reading the one of afakt, and afakt is only one of the products that afakt builds. The model has the kinds of records and their links. It never depends on a system or a requirement of afakt's.

**A product has one, even if its code is in two repositories.** The system at the top of its inventory stands for the whole product.

**A link to one of these records has its repository and its ID.** It still works after somebody changes the title or moves the file.

## Work across repositories and integrations

One piece of work can need changes in two or more repositories, and these can be on different forges. Suppose that a product has its server on one forge and its app on another, and that its issues are in a tracker:

1. Somebody opens an issue in the tracker. In afakt, it becomes a work item of the project.
2. The item is about the systems for the server and the app. Its plan describes both changes.
3. Each repository gets a pull. The one for the app has the other one as its [blocker](../work-management/pulls.md#parts-of-a-pull), so it merges second.
4. Each forge runs its own checks and merges its own pull. In afakt, both pulls are in one list, with their reviews.
5. After both merges, a [verification](../work-management/requirements.md#verifications) looks at one commit from each repository. The item is `done`, and the tracker shows that too.

That works because of these rules:

- **Work items, plans, and questions don't belong to a repository.** Only pulls do, with their heads, merges, and checks.
- **A build changes one repository.** Because of that, the example needs a launch for each pull.
- **No merge covers two repositories.** For some time, the product has only the first half of the change. The plan gives the order, and the product has to work after each merge.
- **Reviews, launches, and lists are the same for every forge and tracker.** Only the integration knows the difference.

## Differences from similar terms

- **A [goal](../work-management/work-items.md#goals)** is a work item with an end. Projects go on, while goals come and go in them.
- **A repository** is one part of a project. A project can have two or more, and one work item can need changes in each.
- **A GitHub project** is a board of issues. In afakt, a board would be a view of a project's work items.

## Rules

- **Each part belongs to one project.** None belongs to two.
- **Links don't leave the project.** A work item is in the same project as its parent and its pulls. That goes for the items that block it, too. Permissions can then end at the project, and a link can't show somebody a title that they may not see.

## Open questions

1. **May links cross projects?** The proposal says no. That has a cost when two projects share a goal, because each one needs a work item of its own.
2. **Can one repository be in two projects?** The proposal says no. Otherwise, both projects would keep a record of the same pull.
3. **Does a product need a record of its own?** The proposal says no, because its top system already stands for it. Most projects have one product, but two or more also work.

## Later

- The order of the work items in a project, and a limit for how much is under way at once.
- Boards, lists, and notifications.
- Members and their permissions, after afakt has a sign-in.
