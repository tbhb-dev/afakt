---
type: Architecture
title: Releases
description: The parts and states of a release, and how it gets its version. Covers starts, decisions, lines with fixes for older versions, and work items.
x-afakt-id: 01mayqgbrceky9fx9h2zf2b8ke
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:25:00Z"
tags: [afakt, release-management, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Releases

A **release** is one version of a [product](../project-management/products.md), made available to whoever uses it. The record begins with the choice of its commits. What a future version should have is a [goal](../work-management/work-items.md#goals).

This page is a proposal.

## Parts of a release

| Part | Meaning | Number |
| --- | --- | --- |
| Product | What it's a version of | 1 |
| [Version](#versions) | The name for this release. No other one of the product ever gets it | 1 |
| [Line](#lines) | The series of versions that it belongs to | 1 |
| Commits | The source of its artifacts, with one for each repository of the product | 1 or more |
| Previous release | The one before it in its line, or the one where the line began | 0 or 1 |
| [Pulls](../work-management/pulls.md) | What's new since the previous release. This follows from the commits | Any |
| Contained products | The factory's other products inside it, such as a library. Each has its release, or its commit if it's in the same repository | Any |
| Artifacts | The files that people get, each with its digest | 1 or more |
| Evidence | The checks of the commits, and for each artifact a list of what's inside and a [signed proof of its origin](https://slsa.dev/spec/v1.2/build-track-basics#build-l2), which the build system writes itself | 1 or more |
| Notes | What's different for users, and what they have to do | 1 |
| [State](#states) | One of the four states | 1 |
| [Channels](publishing.md#channels) | Who it's for | Any |
| [Publications](publishing.md#publications) | Where people get it | 1 or more, or none before it goes out |

[Change management](../change-management/environments.md#deployments) describes the deployments of a release. Often there are none.

**What always comes out together is one product.** If each version of a service is also one of its command line program, they're two [systems](../work-management/requirements.md#systems) of one product, and a release has artifacts for both. With separate versions, they're two products, even in one repository.

## States

| State | Meaning |
| --- | --- |
| `open` | afakt builds or checks it. Nobody else has it yet |
| `released` | At least one destination has it, so somebody may already use it |
| `withdrawn` | Nobody should start to use it any more. It says why, and which release to take instead |
| `dropped` | It never got out, and nobody tries any more |

**Nobody can take back the first publication.** Until then, afakt can still drop a release, for example because its build failed. After that, only a [withdrawal](publishing.md#withdrawals) is possible.

**A failed build gets one more try.** If that fails too, afakt drops the release and opens a `defect` (proposed). Later releases often fail in the same way. Until somebody has fixed the `defect`, afakt adds them to it and doesn't open another one.

**“Partly out” isn't a state,** because the publications show it.

## Versions

A version stands for the same artifacts forever. After a successful build, afakt never builds it again. It never uses the version of a dropped release for another one.

| Setting | What the number says | How afakt finds the next one |
| --- | --- | --- |
| `semantic` | What an update does to somebody's own code, as in [Semantic Versioning](https://semver.org/) | From the pulls in the release |
| `counted` | Only which release is newer | The next number, such as a date or a count of commits |

For `semantic`, each pull says whether it breaks something for users or adds something. On GitHub, its title can say that. The number that goes up follows from the strongest pull in the release. As long as the first number is 0, a break raises the second one. A reviewer judges this too, and for a library, a check can compare the interface with the previous release.

**In each line, versions get their numbers one after another.** That way, two releases can't claim the same one.

## Start

| Setting | A release starts by itself |
| --- | --- |
| `merge` | When the branch of a line has a merge that changes one of the product's artifacts, and no release contains it yet |
| `schedule` | At a set time, if there's something new |
| `request` | Never |

With each setting, a person or an agent can also request a release. If merges come faster than builds, one release has two or more pulls. Anybody with access can pause the releases of a product. Withdrawals go on.

**A finished goal doesn't start a release.** That's a circle, because the goal may only be `done` once its result is out. An agent that works on the goal requests the release instead.

## Before anybody gets it

afakt publishes a release only under these conditions:

1. Each commit is on the branch of its line, and its checks passed.
2. Each pull has its [verdicts](../work-management/reviews.md#verdicts). If somebody merged one without them, the release waits for that review. After `changes-requested`, it waits until the [`defect` from that review](workflows/release/build-and-notes.md#proof-for-the-commits) is `done`, or its repair has merged and only criteria about a release or an environment are still open.
3. If the product has two or more repositories, checks also passed for the parts together.
4. Each artifact has its evidence, and the version is higher than every earlier one in the line.
5. The notes say what to do about each break.
6. The release meets the conditions of a [channel](publishing.md#channels).

**An agent never builds, signs, or publishes.** Programs do that, such as a job in CI. No agent ever gets the credentials for it.

## Who decides

**Releases don't need a person.** Other agents have reviewed each pull, and programs check the rest. If an agent requests a release, that's enough. That's also true for the first release of a product, and for a new public place.

A person decides only in these cases:

- **An app for everybody in a store needs a yes,** because another company judges it under the operator's name. Any other channel can require one too. afakt gets it with a [question](../work-management/questions.md), and the answer is for this one release.
- **Only the operator can remove that condition.** An agent that did it would give itself their authority.
- **Only the operator can delete a version that people may use, or take a whole app out of a store.** Nobody can bring back a deleted version.

## Lines

A **line** is a series of versions that gets fixes of its own, such as version 4 while 5 is the newest. Most products have only one, and there the answer to every defect is the newest release.

| Part | Meaning | Number |
| --- | --- | --- |
| Name | Such as `4` | 1 |
| Branch | Where its commits are, in each repository of the product. The newest line uses the main branch | 1 or more |
| Support | Whether it still gets fixes, which follows from the setting of the product | 1 |

- **An older line gets its branch with its first fix.** The branch starts at the newest release of that line.
- **Each line needs a pull of its own.** The fix goes to the main branch first, or the next major version would have the defect again. If the code exists only in the old line, the pull goes straight there.
- **It's still one work item,** with a criterion for each line. Each of them [holds](../work-management/requirements.md#verifications) once the fix works on the branch of its line.
- **A new major version can end the support of the oldest line.** Its notes say so. Nobody withdraws the old releases for that.

**Who still uses an old version?** For the factory's own products, the contained products answer that. afakt can't know it about people outside, and only has the notes to tell them.

## Work items and releases

For each [work item](../work-management/work-items.md), afakt works out where its result is out already. An item is out in a channel when the newest release there contains its merged pulls. It runs in an [environment](../change-management/environments.md#deployments) when the running deployment there has such a release. With two lines, each counts its own pulls.

- **Nobody stores that as a state.** The answer can change, for example after a withdrawal.
- **`done` doesn't wait for a release by itself.** Better tests are useful without one.
- **If users need the result, a criterion says so.** One example is “the newest version 4 doesn't crash on an empty file.” Its [verification](../work-management/requirements.md#verifications) then looks at the release and not at a commit.
- **For a hosted service, being out isn't enough.** The criterion is about an environment, and the verification looks at what runs there.
- **After a withdrawal, the old item stays `done`.** Its fix needs a new item.

## Open questions

1. **How does afakt know which products a merge changes?** The proposal is a list of folders for each product, also for the code that two of them share. A build tool that knows the dependencies can give a better answer.
2. **Which defects get a fix in older lines?** The proposal is security holes, lost data, and whatever somebody asks for. Everything else only goes into the newest line.
3. **Does the support of an older line also need a date?** The proposal is to add one when a product has users who need it.
