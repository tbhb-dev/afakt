---
type: Index
title: Release management
description: The domain model for releases, publications, channels, and version lines, and the settings that fit it to libraries, apps, and services. For people and agents who build afakt.
status: draft
updated: "2026-12-28"
tags: [afakt, release-management, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Release management

A **release** is one version of a [product](../project-management/products.md), made available to whoever uses it. These pages define what afakt knows about releases. The design has no code yet. Except for the [settled points](#settled-points), it's a proposal.

Users get a library in another way than an app from a store or a hosted service. afakt has one model for every product. The differences are in five [settings](#settings-of-a-product).

## The model in one picture

![Each product has lines, channels, and destinations. The releases belong to a line. Each one contains pulls, which connect to any number of work items. It also has artifacts and goes into channels. For each destination, there's one publication with its attempts. A deployment puts a release into an environment, which can follow a channel. The boxes of products, pulls, work items, deployments, and environments have dashed lines, because other pages describe them.](./model.d2)

Other pages describe the dashed boxes. For deployments and environments, that's [change management](../change-management/environments.md).

- **A [release](releases.md) has one version, and always the same artifacts.** If one file has to change, that takes another version.
- **A [destination](publishing.md#destinations) is where people get it,** such as a package registry or a store.
- **A [publication](publishing.md#publications) is one release at one destination.** It says what's there now, while the release says what should be.
- **An [attempt](publishing.md#attempts) tries to make the two agree.** It can fail at one destination and succeed at another.
- **A [channel](publishing.md#channels) says who gets which releases,** such as `beta` or `stable`. Moving on to the next channel is a step of the same release.
- **A [line](releases.md#lines) is a series of versions with fixes of its own.** Most products have only one.
- **A release isn't a deployment.** It only makes a version available. What puts it into an environment is a deployment, and [not every product has those](#the-end-of-a-release).
- **A work item can be `Done` before its result is out.** If users have to have it, [a criterion says so](releases.md#work-items-and-releases).

## Settings of a product

| Setting | Question | Values | Without a choice |
| --- | --- | --- | --- |
| [Start](releases.md#start) | When does a release start by itself? | `merge`, `schedule`, or `request` | `merge` |
| [Versions](releases.md#versions) | What does the number say? | `semantic` or `counted` | `counted` |
| [Older lines](releases.md#lines) | Which major versions before the newest one still get fixes? | The last one, the last two, and so on | None |
| [Destinations](publishing.md#destinations) | Where do people get it? | 1 or more | None. The product needs one before its first release |
| [Channels](publishing.md#channels) | Who gets which releases, and after what? | 1 or more, each with conditions | `stable`, without extra conditions |

A new product only needs a destination. An agent can change the settings later, except for [what's up to the operator](releases.md#who-decides).

## Models of release

No product has a type such as “library”, because its settings already say everything. These are examples:

| Product | Start | Versions | Older lines | Destinations | Channels |
| --- | --- | --- | --- | --- | --- |
| Library | `request` | `semantic` | The last one or two | A package registry | `beta` if it needs one, and `stable` |
| Program that updates itself | `merge` | `counted` | None | A file server with a signed list | `dev`, then `stable` |
| App in a store | `schedule` | `counted` | None | The store, which reviews it first | `beta`, then `stable` after a person's yes |
| Hosted service | `merge` | `counted` | None | An image registry | `dev`, then `stable` after a check in the test environment |
| Image or chart that others run | `request` | `semantic` | The last one or two | An image registry, and one for the chart | `stable` |
| Website or docs | `merge` | `counted` | None | Storage for the finished pages | `stable` |
| Tool only for the operator | `merge` | `counted` | None | A private registry | `stable` |

## The end of a release

**Who decides what runs there?** If that's the factory, the place is an environment, and a deployment follows the release. If it's somebody else or their program, the release ends once its channel offers it.

| Product | The release ends when | What comes next |
| --- | --- | --- |
| Library | The registry has it | Its users raise the version in their own code. In the factory's products, that's a pull |
| Program that updates itself | The list names it | It updates itself, without a record in afakt. Only a computer that the factory manages is an environment |
| App in a store | The store offers it | Phones update themselves |
| Hosted service | The registry has the image | A deployment for each environment |
| Image or chart that others run | Both registries have it | Others deploy it, without a record in afakt |
| Website or docs | The finished pages are in storage | A deployment makes them the live site. If the host does both in one step, afakt writes both records |
| Tool only for the operator | The registry has it | A deployment if afakt manages the computer. Otherwise, the operator installs it |

**Publishing is an exception to the rule for changes.** In afakt's model, whatever alters something outside a repository is a change. Publishing and withdrawing do that too. Their record is the publication, though, as the merge is for a branch. Everything around them stays a change, such as a deployment, the account and the credentials for a new destination, and the cleanup of old artifacts.

## An example

An app and the library that it uses are two products in one repository. Other people get the library from a package registry. Its newest version is 5.2.0, and version 4 still gets fixes. Then a user reports that the library crashes on an empty file.

1. The report becomes a [work item](../work-management/work-items.md) of the type `Defect`, about both products. Its first two criteria say that the newest version 5 and the newest version 4 don't crash. The third one says the same about the app in its `stable` channel.
2. An agent opens a [pull](../work-management/pulls.md) to the main branch. Its merge changes both products, because the app contains the library.
3. The app releases after each merge. Its new release is in the `dev` channel within minutes.
4. The library releases on request, and the agent requests one. The only news since 5.2.0 is a fix, which makes it 5.2.1.
5. A second pull brings the fix to the branch of line 4. Somebody reviews that one as well. The release is 4.9.3, and 5.2.1 stays the newest version of the library.
6. The app's release has now been in `dev` for a day, which is the condition of `stable`. It goes there without another build, and the app updates itself on the computers of its users.
7. For each criterion, a [verification](../work-management/requirements.md#verifications) looks at the release. All three pass, and the item is `Done`.

That took one work item, two pulls, and three releases. Nobody deployed anything.

## Who keeps the record

| Part | Last word |
| --- | --- |
| Settings, releases, lines, channels, publications, and attempts | afakt |
| Whether a destination has a version, and what somebody there decided about it | The destination. afakt reads it again before it acts |

A release has the [parts of every record](../work-management/index.md#parts-of-every-record) too. If somebody makes one without afakt, it gets a record as well, with a note of what's missing, such as the proof of its origin. The operator hears about it.

## afakt's own requirements

These drafts have the promises that matter most:

- [Only a release with its evidence gets out](../../../../../../requirements/server/work-service/release-with-evidence.yaml)
- [A version never gets other content](../../../../../../requirements/server/integration-service/version-stays-the-same.yaml)
- [A bad release goes away everywhere](../../../../../../requirements/server/work-service/bad-release-goes-away.yaml)
- [Each environment gets the releases that it follows](../../../../../../requirements/server/work-service/release-reaches-environment.yaml)

## Settled points

- Release management is a design of its own, beside [change](../change-management/index.md), [incident](../incident-management/index.md), and [problem](../problem-management/index.md) management.
- It has to fit different models of release, such as those of libraries and apps.
- Publishing and withdrawing aren't changes.

## Names

- **Release** is the record in afakt. On GitHub, it's a page with files, which is one of the possible destinations. A tag in Git is only a name for a commit.
- **Channel** never means a chat or a connection here.
- **Withdraw** means that nobody should start to use a version any more. Registries say yank, deprecate, or retract.

## Open questions

1. **Where are the settings of a product?** The proposal is in its record in afakt, where each edit needs a review by somebody else. In a file, the same pull could loosen a condition and use that right away.

## Later

- **A part of the users first.** Some stores can start with a small share of the users. For now, a channel such as `beta` does that job.
- **Events, faults, and alarms** of release management.
