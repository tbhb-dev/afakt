---
type: Architecture
title: Publishing
description: How a release gets to its users, and what happens when it's bad. Covers destinations, channels, publications, attempts, withdrawals, and the work for agents.
x-afakt-id: 01mayqgbt5f368zvhkkdq8agwc
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:25:00Z"
tags: [afakt, release-management, architecture]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Publishing

A [release](releases.md) says what should be out. Each of its **publications** says what one destination has. They can differ while a registry is down or a store hasn't answered.

This page is a proposal.

## Destinations

A **destination** is where people or environments get a release, and never where it runs.

| Part | Meaning | Number |
| --- | --- | --- |
| [Integration](../project-management/integrations.md) | The outside system, with its credentials | 1, or none if afakt keeps the files itself |
| Address | The name of the package, the image, or the app there | 1 |
| Artifacts | Which ones go there | 1 or more |
| Channels | Whose releases go there | 1 or more |
| Blockers | Destinations that need the release first. For a chart, that's the registry with its image | Any |

What a kind of destination allows isn't a setting, because the integration knows it:

| Kind | How a channel looks there | What a withdrawal does |
| --- | --- | --- |
| Package registry | A tag such as `latest`, or a version with a suffix such as `-beta.1`. The upload sets either one in the same write | Marks the version. npm then [shows a warning](https://docs.npmjs.com/deprecating-and-undeprecating-packages-or-package-versions/), and with PyPI, [only exact requests](https://docs.pypi.org/project-management/yanking/) still get it |
| Image registry | A tag that moves from one image to the next | Moves the tag to another release. The image is still there under its digest |
| Store | A group of testers, or everybody | Google Play [offers the version before](https://support.google.com/googleplay/android-developer/answer/16285429). The App Store [needs an update](https://developer.apple.com/help/app-store-connect/manage-your-apps-availability/make-a-version-unavailable-for-download/), or the whole app has to go. Only a [higher version](https://developer.android.com/studio/publish/versioning) replaces what people have |
| File server with a signed list | An entry in the list. The list [expires](https://theupdateframework.github.io/specification/latest/), or somebody could hide a newer one | Removes the entry |
| Repository | A suffix of the version, in a Git tag that [nobody may move](https://go.dev/doc/modules/publishing) | A later version [says which one is bad](https://go.dev/ref/mod#go-mod-file-retract) |

## Channels

A **channel** is a name for the releases that some of the users get, such as `dev`, `beta`, or `stable`.

| Part | Meaning | Number |
| --- | --- | --- |
| Name | What users choose | 1 |
| Conditions | What a release needs before it goes in | Any |

Most conditions are about proof, such as some time in another channel, or a check that passed in an environment. A channel can also require a verdict on the release or a person's yes.

- **A channel offers the newest release of each line.** Withdrawn ones don't count. With 5.2.1 and 4.9.3 out, new users get 5.2.1, and nobody on version 5 goes back to 4.
- **Another channel is a step of the same release.** Nobody builds it again. People get the same files in `stable` that worked in `beta`.
- **Time in a channel goes on after a newer release replaces it there.** The newer one contains the same pulls, so a defect in them still shows up.
- **If the version has to change, it's a new release.** The name `2.0.0-beta.1` is inside the package, so `2.0.0` is another build with its own checks.
- **An environment can follow a channel.** Each new release there then starts a change, which leads to a deployment.

For a program that updates itself, these conditions are the last chance to stop a release.

## Publications

| State | Meaning |
| --- | --- |
| `waiting` | The destination doesn't have the release yet. The newest attempt says why |
| `published` | It's there, in the channels that the publication lists |
| `skipped` | It never goes there, with the reason |
| `withdrawn` | It's out of every channel there, or marked as bad |

**A release gets one for each destination of its channels.** Another channel can add more of them.

## Attempts

An **attempt** is one try to change what a destination has. It can put a release there or add it to a channel. A withdrawal needs one too, and so does undoing it. Each is `running`, `succeeded`, or `failed`, and a failed one has its cause.

- **A review by a store is part of the attempt.** It's `running` until the store answers. After a no, it has `failed`, with the store's reasons.
- **Each attempt uses the same artifacts.** If one of them is wrong, only a new release helps.
- **After a lost answer, afakt looks first.** If the destination has this version with the same digest, the artifacts are there. For a channel or a withdrawal, afakt also reads the tag, the list, or the mark. With another digest, afakt stops and tells the operator, because somebody else may have published there. Stores make [files of their own](https://developer.android.com/guide/app-bundle) from an upload, so there afakt compares the version and the number of the build.
- **A channel moves last.** At each destination, the artifacts are there before the channel points to them, or both arrive [in one write](workflows/publication/attempts.md#the-writes-of-an-attempt).

## When only a part gets out

Suppose that a hosted service releases after each merge. Its command line program has the same version and goes to two package registries, and one of them is down.

1. The image and the first package are `published`, so the release is `released`. The other package is `waiting`.
2. The deployment only needs the image, so it doesn't wait. Destinations never wait for each other, unless one is a blocker.
3. afakt tries the second registry again. After a day, it tells the operator.
4. In the meantime, the next merge makes another release. Now the older package is `skipped`, because in each channel, only the newest release of a line waits. One that a store is already reviewing stays until the store has answered.
5. When the registry is back, it gets the newest package.

Until then, users of that registry have an older program, and the service has to work with it.

After a refusal, trying again doesn't help. A program [writes a work item](workflows/index.md#work-items-from-these-workflows) with the reason. The agent that completes the item finds out whether the code needs a repair, or whether [a person has to do something](../work-management/workflows/work-item/verification.md#a-persons-action).

## Withdrawals

Most defects only need a newer release. A withdrawal is for a version that does more harm than having none. It may lose data or have a security hole, or somebody published it by mistake.

1. **Withdraw it.** The release gets a reason, with a link to the record behind it, such as an incident or a work item. Where the destination allows that, its channels then offer the one before it.
2. **Fix it with a higher version.** A package registry [never accepts](https://docs.npmjs.com/policies/unpublish/) a changed file for the same version. In an image registry, [tags can move](https://docs.docker.com/build/building/best-practices/#pin-base-image-versions), but afakt never moves the one of a version. If the fix takes long, the old code gets a new version.
3. **Tell the users.** The notes of the bad release and of its replacement both say what's wrong and what to do.
4. **Find who contains it.** Each product of the factory whose newest release contains the bad code gets a `Defect`, which [a program writes](workflows/index.md#work-items-from-these-workflows). Other releases with it need a withdrawal too.

**An agent may withdraw a release alone.** It only stops the spread. Somebody can undo it. Deleting a version can break the builds of others. That's [up to the operator](releases.md#who-decides), as is taking a whole app out of a store. Even a leaked password is no reason, since only a new password helps. A withdrawal doesn't need an incident either. A library runs in the programs of other people, and its defects often arrive as reports.

**A withdrawal doesn't stop what already runs.** No new deployment can use the release, and afakt [opens a change](../change-management/environments.md#environments) wherever it runs. Going back in one environment isn't a withdrawal, because the release may be fine elsewhere.

**A withdrawal that fails is urgent.** If a destination still offers the release after 15 minutes (proposed), the operator gets a message with its address and the reason. A withdrawal also goes first there, ahead of every other attempt.

## Work for agents

Most releases need only programs, which can also write the notes from the titles of the pulls. Agents do these [kinds of work](../work-management/agents.md#kinds-of-work):

| Kind | Subject | Result |
| --- | --- | --- |
| `notes`, a new kind | An `open` release with a `semantic` version, or with news that users have to understand | Its notes |
| `Review` | A release, if a channel requires a verdict | A verdict on its version and its notes |
| `Verify` | A criterion about something that has to be out | A verification of the release |

[A program writes the work item](workflows/index.md#work-items-from-these-workflows) after a second failed build, a refusal, or a withdrawal. Agents only start on it afterward.

A `Build` for an older line starts from the branch of that line, so a work item can have one for each line.

## Open questions

1. **How long do old artifacts stay?** The proposal is forever for `semantic` versions. For `counted` ones, afakt keeps the newest ones and whatever still runs somewhere.
