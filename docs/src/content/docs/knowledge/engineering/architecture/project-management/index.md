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
| Needs and requirements | Files in its repositories | [Work and requirements](../work-management/requirements.md) |
| Secrets and LLM profiles | Any number | [Secrets architecture](../secrets/index.md) |

The [subject of an event](../08-crosscutting-concepts.md) contains the project, so a client can follow one project.

Workers don't belong to a project. They're the computers that run the workloads of all projects.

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

## Later

- The order of the work items in a project, and a limit for how much is under way at once.
- Boards, lists, and notifications.
- Members and their permissions, after afakt has a sign-in.
