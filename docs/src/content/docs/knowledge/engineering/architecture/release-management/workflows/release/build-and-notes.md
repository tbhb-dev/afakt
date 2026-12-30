---
type: Architecture
title: Build and notes in the release workflow
description: The proof for the commits of a release, what follows after a failed build, and how the notes come about.
x-afakt-id: 01mb12wmpwev3tpevktrq19efa
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Build and notes, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Build and notes in the release workflow

This page says how a release in the [release workflow](index.md) gets its proof and its artifacts, and where the notes come from.

## Proof for the commits

The proof comes before the build, because that's the first step with a high cost. `CheckCommits` looks at the first three [conditions](../../releases.md#before-anybody-gets-it):

1. Each commit is on the branch of its line, and its checks have passed.
2. Each pull since the previous release has an approval that counts. If a late review asked for changes, its `Defect` has to be `Done` instead. It's also enough if the repair has merged with its approval, and the only criteria still open are [ones that a release or an environment has to meet](../../releases.md#work-items-and-releases).
3. If the product has two or more repositories, the checks have also passed for the parts together.

**A pull without an approval that counts gets its review from the [pull workflow](../../../work-management/workflows/pull/index.md#moves)** (proposed). If the approval stops counting after the merge, the work service starts that workflow again. This one only waits.

**Those criteria don't hold back the release** (proposed). Otherwise, the release and the `Defect` would wait for each other. The other criteria get their verifications in the meantime. The check in an environment follows the deployment, on the same `Defect`.

**A release never changes its commits.** If one of them needs a repair, the release waits until that has merged. Then it can't go out any more, because the repair isn't in it. In one transaction, afakt drops it and opens the next release with both. That one [replaces it](../index.md#who-opens-a-release), so nobody has to request it again.

## A failed build

`StartBuild` gives the build system the commits, the version, and the number of the try. The system makes the artifacts and signs their origin itself.

- **Only one result counts.** `StoreArtifacts` accepts it from the newest try, and only if the release has no artifacts yet. Another build of the same version can have another digest, and then nobody would know which one is the release.
- **Only one build runs at a time.** The second try has to wait until the build system says that the first one is over. If no answer comes for an hour, afakt tells somebody. If the system no longer knows the build, it counts as failed.
- **Missing evidence is a failure too.** That's the case if an artifact has no list of its contents, or if the proof of its origin names other commits or another builder.
- **An outage doesn't count.** If a [known fault](../../../work-management/waiting.md#kinds-of-wait) explains the failure, the workflow waits for its end.

After the second failure, `DropRelease` does this in one transaction:

1. It sets the release to `dropped`, with the reason. Nobody gets this version again.
2. It looks for an open `Defect` about failed builds of this line, and adds the release there. Without one, it writes a new item, with the two logs as its origin.
3. It opens the next release if the [start of the product](../index.md#who-opens-a-release) calls for one. With `merge`, one of the product's artifacts has to have changed since. With `request`, only another request counts.

The [work item workflow](../../../work-management/workflows/work-item/index.md) takes the item from there, and work on it [waits for the operator's yes](../index.md#work-items-from-these-workflows). A program writes it, and not an agent, so a failure of this workflow can't leave a dropped release without its `Defect`.

## Notes

A program writes the notes from the titles of the pulls. An agent for `notes` does it in these cases:

- The version is `semantic`.
- A pull says that it breaks something for users.
- A reviewer has asked for changes.

`CheckNotes` accepts them if they name each break with what users have to do about it, and if they belong to this attempt. An agent's text is a draft until then. If the release before this one is `withdrawn`, the notes also say what was wrong with it.

**Anybody with access can edit the notes later.** Every edit makes a new version of them, and verdicts and answers for the old one [no longer count](../publication/conditions.md#how-long-a-permission-counts). Destinations that have the release already keep their version of the notes (proposed).

### A wrong version

A reviewer can find that the number is wrong, for example because a pull breaks something and doesn't say so. Better notes can't repair that.

The version is inside the artifacts, so only another release helps. From the agent for `notes` comes the name of the pull, with what it should have said. afakt stores this at the pull (proposed), and opens the next release from the same commits or newer ones. That one [replaces the wrong one](../index.md#who-opens-a-release), so it doesn't need another request.

No other channel gets the wrong one. If a destination has it already, the notes of the next one say so. Whoever sees harm in it can also request its withdrawal.
