---
type: RFC
title: Building, checking, and deploying
description: Proposes that builds, checks, and deployments stay in the areas that have them, without an area for deployments. For the operator, who decides, and for people and agents who build afakt.
x-afakt-id: 01mb11dr3vea3ss3yfr8s48kjp
x-afakt-label: RFC-0007
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T14:00:00Z"
tags: [deployments, change-management, release-management]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Building, checking, and deploying

## Problem

Do building, checking, and deploying need an area of their own? The workflow overviews disagree. In the change overview, a future deployment area sets the order of computers and customer environments. In the release overview, deployments belong to change management, with a design of their own still possible. Neither the incident nor the problem overview gives a firm answer.

## Proposal

Keep checks in work management, builds and publishing in release management, and deploying in change management.

- **Work management** records checks against commits. Checks can run before a merge.
- **Release management** selects commits and a version for the release. The release has the signed artifacts from the build and their evidence. Each destination has its own publication. The channel sets the conditions for offering the release.
- **Change management** records what belongs in each environment and how to bring it there. Environments follow channels. For each change, the attempts record the work, checks, and ways back. An attempt can undo its work. Going back later takes a new change. A deployment identifies what arrived, and a hold can stop the release from spreading.

### Release 214 stops halfway

A service starts on release 213 in test and in four customer environments. When release 214 passes in test, it enters the stable channel. The deployment succeeds in the first customer environment. In the next, the check and the way back both fail. That change records which steps completed and leaves the deployment `halfway`. Only incident work or another attempt of that change can start there. A hold leaves the two remaining customers on 213. The release stays `released`, and the successful deployments keep running. If someone withdraws the release, afakt opens new changes where it runs.

### Deployment identity and state

A deployment identifies one release in one environment through one change. It can run for weeks after its change finishes. That's the strongest reason to give it an area of its own. Its state still follows from changes in that environment. Replacing or removing the release takes a change. afakt records work done by hand as a change too. If the release breaks later, the environment checks can open an incident, and a change repairs it. A separate record of the same state could disagree with the changes that determine it.

A rollout record would give the operator one place to see a release across environments. Channels already set the order, holds record stops, and a view can show where the release runs. A rollout also has no clear end. If release 215 has the repair, the customers still on 213 can go straight to 215. They may never get 214.

The answer would have to change if something could happen to a deployment without a change in its environment.

### Options

![Current areas in the top row, a deployment area in the middle row, and a delivery area for the whole pipeline in the bottom row.](./options.d2)

1. **Keep the present areas (recommended).** Deployments stay with the changes that bring them about. A running deployment can outlast the attempt that brought it in, so readers need to see its current state across changes.
2. **Give deployments an area.** Environments and deployments move together, giving ongoing deployments a home after their changes finish. Targets, holds, and turns still serve other changes, including changes to a domain name. The new workflow would start a change and copy the result when it finishes. A crash could leave the records disagreeing. Giving deployments their own attempts would duplicate approvals, holds, and ways back. Deployments and changes could then run attempts concurrently in one environment.
3. **Give the whole pipeline an area.** One run is easy to follow when one merge makes one release for one environment. A release can include more than one merge and can wait before entering another channel. Checks can precede a merge. Each destination and environment can fail on its own, and a library has no environment.

The choice of computers can wait. Checks and builds use the same records wherever they run.

## Decisions to make

**Do building, checking, and deploying stay in the areas that have them, without a new one?**

- **Yes (recommended).** Leave the records in their areas and add [the deployment details](details.md) to the existing designs. afakt has to work out the state of an ongoing deployment from its changes.
- **No.** An area for deployments is the next best option. Move environments and deployments out of change management and design that area before building deployments. Its separate workflow would have to keep its records in agreement with change management.
