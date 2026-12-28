---
type: Index
title: Work management
description: The domain model for work items, plans, pulls, reviews, and checks, and the links between them. For people and agents who build afakt.
status: draft
updated: "2026-12-28"
tags: [afakt, work-management, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Work management

These pages define what afakt knows about work, from what somebody wants to the code that delivers it. They describe a planned design without any code yet. The domain model comes first, and storage, routes, commands, and screens follow from it.

The execution layer doesn't know this model. It runs [agent launches](../../../terms/agent-launch.md), whatever they're for, and work management calls the same API as everybody else.

## The model in one picture

![Projects have repositories and work items. Each launch works on a work item, which can have a plan. Work items connect to any number of pulls, and pulls to any number of work items. Each pull belongs to one repository and has one head at a time. Reviews judge plans and heads, and checks run on heads. The boxes of repositories, pulls, heads, and checks have dashed lines, because they come from the forge.](./model.d2)

Dashed boxes come from the forge, and afakt keeps the rest.

- **A [work item](work-items.md) is something that somebody wants done.** It includes the reason, and the criteria that show when it's `done`.
- **A [plan](work-items.md#plan) describes how to do it.** Small work items don't need one.
- **A [pull](pulls.md) proposes a change to the code of one repository.** On GitHub, that's a pull request.
- **Work items and pulls connect freely.** Either can have any number of the other, or none.
- **[Reviews and checks](reviews.md) belong to one version of what they judged.** After a push, the old ones no longer count.
- **A merge never finishes a work item.** Only its criteria can.

## An example

Somebody says that tests take too long, and that they want the results within ten minutes.

1. That becomes a work item. Its intent has the person's own words. The criterion is that half of all test runs end within ten minutes.
2. An agent splits the work into three children. One reuses more results, another skips tests that a change can't break, and the last one deletes needless tests.
3. The first child is big enough for a plan, which somebody else reviews. It takes two pulls in two repositories. One of these also helps the second child, and belongs to both.
4. After the merges, the criteria of every child hold, and all three are `done`.
5. The first item isn't. Its criterion is about the time, and half of the runs still take over 14 minutes. Somebody adds a fourth child.

In the meantime, a bot opens a pull that updates a dependency. It has no work item, and doesn't need one.

## Who keeps the record

| Part | Record |
| --- | --- |
| Projects, work items, criteria, and plans | afakt |
| The link between a pull and a work item | afakt |
| The launch behind a plan, a head, or a review | afakt |
| Reviews by agents in afakt | afakt, which also posts them on the forge |
| Repositories, pulls, heads, and the merge queue | The forge. afakt keeps a copy, and reads the forge again before it acts |
| Checks, and reviews that people write on the forge | The forge. afakt keeps a copy |

## Settled points

Decisions exist only for the points in this list. Treat everything else on these pages as a proposal.

- The names of the entities are work item and pull.
- A [project](../project-management/index.md) is the container for work items and much else.
- Big changes go from the intent to a work item, then to a plan, the build, the review, and the merge. Somebody checks the result of each step before the next one starts.

## Names

- **Work item.** An issue is a record on GitHub.
- **Pull** means the record in afakt, and pull request the one on GitHub. Downloading an image is always an image pull, as in the route `/image-pulls`.
- **Head** is the commit that a pull proposes. It isn't called a revision, because `revision` counts the changes to a record in afakt's API.
- **Plan** describes how to do one work item, and never the order of the items in a project.
- **Change** has only its ordinary meaning.

## Open questions

1. **Does afakt keep the work items?** These pages assume it, with GitHub for pull requests, the merge queue, and CI. The other way is to keep them as GitHub issues, with a copy in afakt.
2. **Which types of work items does afakt have?** See the [questions about work items](work-items.md#open-questions).
3. **How do people without access report something?** On a public repository, they expect to open an issue on GitHub.
