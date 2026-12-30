---
type: Index
title: Project management
description: The project as the container for repositories, work, agents, and secrets, with links to the architecture pages about each part. For people and agents who build afakt.
status: draft
updated: "2026-12-29"
tags: [afakt, project-management, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Project management

A **project** is the container for everything that belongs together. It has the repositories, the work items, the agents, and the secrets that they need. No two projects have the same name.

This page is a planned design, and a proposal except for the [settled points](../work-management/index.md#settled-points). The code covers only workspaces, workloads, secrets, and LLM profiles today, and the storage of projects and their repositories.

## Parts of a project

| Part | In one project | Page |
| --- | --- | --- |
| Integrations with outside systems | Any number | [Integrations](integrations.md) |
| Repositories | Any number | [Pulls](../work-management/pulls.md#repositories) |
| Work items and their plans | Any number | [Work items](../work-management/work-items.md) |
| Pulls and their merges | Those of its repositories | [Pulls](../work-management/pulls.md) |
| Reviews and checks | Those of its work items, plans, and pulls | [Reviews and checks](../work-management/reviews.md) |
| Agents, with their launches | Any number | [Agent architecture](../agents/index.md) |
| Workloads and workspaces | Any number | [Workload architecture](../workloads/index.md) |
| Products, with their knowledge bases | Any number | [Products](products.md) |
| Releases | Those of its products | [Releases](../release-management/releases.md) |
| Changes and their targets | Any number | [Changes](../change-management/changes.md) |
| Incidents and problems | Any number | [Incidents](../incident-management/incidents.md) and [problems](../problem-management/problems.md) |
| Secrets and LLM profiles | Any number | [Secrets architecture](../secrets/index.md) |

Each [event](../events/envelope.md#names) contains its project, so the server can send a client only those of one project.

Planned [workflows](workflows/index.md) keep a project's records and its forge in step. They're part of the [integration service](integration-service/index.md).

Workers don't belong to a project. They're the computers that run the workloads of all projects. The server doesn't belong to one either, because it keeps them all. Neither do its [forge connection and the installations](integrations.md#parts-of-an-integration), which any number of projects can use.

## Work across repositories and integrations

One piece of work can need changes in two or more repositories, and these can be on different forges. Suppose that a product has its server on one forge and its app on another, and that its issues are in a tracker:

1. Somebody with access opens an issue in the tracker. In afakt, it becomes a work item of the project.
2. The item is about the systems for the server and the app. Its plan describes both changes.
3. Each repository gets a pull. The one for the app has the other one as its [blocker](../work-management/pulls.md#parts-of-a-pull), so it merges second.
4. Each forge runs its own checks and merges its own pull. In afakt, both pulls are in one list, with their reviews.
5. After both merges, a [verification](../work-management/requirements.md#verifications) looks at one commit from each repository. The item is `done`, and the tracker shows that too.

That works because of these rules:

- **Work items, plans, and questions don't belong to a repository.** Only pulls do, with their heads, merges, and checks.
- **A build changes one repository.** Because of that, the example needs an agent for each pull.
- **No merge covers two repositories.** For some time, the product has only the first half of the change. The plan gives the order, and the product has to work after each merge.
- **Reviews, agents, and lists are the same for every forge and tracker.** Only the integration knows the difference.

## Differences from similar terms

- **A [goal](../work-management/work-items.md#goals)** is a work item with an end. Projects go on, while goals come and go in them.
- **A [product](products.md)** is what a project makes. A project can have two or more, and a new one often has none.
- **A repository** is one part of a project. A project can have two or more, and one work item can need changes in each.
- **A GitHub project** is a board of issues. In afakt, a board would be a view of a project's work items.

## Rules

- **Each part belongs to one project.** None belongs to two.
- **Each record has [version history](../work-management/history.md),** so anybody can see what it said before.
- **Links don't leave the project.** A work item is in the same project as its parent and its pulls. That goes for the items that block it, too. Permissions can then end at the project, and a link can't show somebody a title that they may not see.

## Open questions

1. **May links cross projects?** The proposal says no. That has a cost when two projects share a goal, because each one needs a work item of its own.
2. **Can one repository be in two projects?** The proposal says no. Otherwise, both projects would keep a record of the same pull.

## Later

- The order of the work items in a project, and a limit for how much is under way at once.
- Boards, lists, and notifications.
- Members and their permissions, after afakt has a sign-in.
