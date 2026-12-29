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

afakt's model has areas for work, releases, changes, incidents, and problems. Do building, checking, and deploying need one too?

## Summary

**The proposal is no.** Each of them has a place already:

- **Checks** stay in work management. They belong to a commit.
- **Builds** and publishing stay in release management. They belong to a release.
- **Deploying** stays in change management. Bringing a release into an environment is a change, and the deployment is what's there afterward.

A new area would need a record that lives a life of its own. A deployment doesn't. [One release that stops halfway](#one-release-that-stops-halfway) shows that nothing happens to it without a change. Some details are missing, and [they fit into the pages that exist](#what-comes-with-a-yes).

There's [one question](#the-question) for the operator. Everything here is a proposal, and nobody has built the records of releases, changes, or deployments yet.

## From a merge to a running release

| What has to happen | Record that has it | Area |
| --- | --- | --- |
| Check the commit | A [check](../../engineering/architecture/work-management/reviews.md#checks) | Work |
| Choose the commits and the version | A [release](../../engineering/architecture/release-management/releases.md) | Release |
| Build and sign the packages | The release. It has the artifacts and their evidence, and a second failed build leaves a `defect` | Release |
| Put them where environments and people get them | A [publication](../../engineering/architecture/release-management/publishing.md#publications) for each destination | Release |
| Say which users may get a release | The conditions of a [channel](../../engineering/architecture/release-management/publishing.md#channels) | Release |
| Say what belongs where | An [environment](../../engineering/architecture/change-management/environments.md#environments), which follows a channel | Change |
| Bring the release in | A [change](../../engineering/architecture/change-management/changes.md) and its attempts | Change |
| Know what runs there | A [deployment](../../engineering/architecture/change-management/environments.md#deployments) | Change |
| Go back | The ways back of the attempt, or later a new change | Change |
| Keep a bad release from spreading | A [hold](../../engineering/architecture/change-management/environments.md#holds) | Change |

**These points have no place yet:**

- the state of a deployment whose way back has failed too,
- the order of environments that follow the same channel,
- a view that shows where a release runs already,
- a preview of a pull, which runs something that isn't a release,
- a check of the signature right before a deployment.

Where checks and builds run is open too. That's a decision about computers and cost. The records are the same wherever they run, so no option here depends on it.

## One release that stops halfway

A service has a test environment and a copy for each of four customers: `east`, `north`, `south`, and `west`. Each runs release 213. The customers' environments follow the channel `stable`, which takes only what has worked in the test environment. Now release 214 comes out.

1. In the test environment, 214 works. It gets into `stable`.
2. In `east`, it works too.
3. In `north`, the check fails. The attempt goes back, and the way back fails as well.
4. `south` and `west` haven't started.

Now 214 runs in the test environment and in `east`, and 213 in `south` and `west`. `north` is somewhere between. Which record knows what?

| Question | Answer | Record |
| --- | --- | --- |
| Is 214 still out? | Yes, it's `released`. A failure in one environment doesn't alter that | The release |
| What happened in `north`, step by step? | The attempt is `halfway`, with a result for each step | The change for `north` |
| Can anything else start there? | Only work for an incident, or the next attempt of this change | The same change, which keeps its target |
| Why does nothing happen in `south` and `west`? | 214 has failed elsewhere | The hold |
| What runs in `east`? | 214, because the last change that worked there brought it | The change for `east` |
| Does `east` go back? | Not by itself. If 214 is bad everywhere, somebody withdraws it, and afakt opens a change wherever it runs | The release, and a new change |
| Where has 214 arrived? | It runs in 2 of 5 environments, 1 is halfway, and 2 wait | None. It follows from the rows above |

**A deployment has an identity, but no life of its own.** Its identity is one release, in one environment, through one change. The change is soon `done`, and the release can run for weeks after that. That's the best argument for an area. But look at what can end or alter a deployment:

- Another release takes its place, or somebody removes the product. Both are changes.
- Somebody updates the environment by hand. afakt [writes that down as a change](../../engineering/architecture/change-management/changes.md#changes-from-outside).
- It breaks later. The checks of the environment notice that and open an incident, and a change repairs it.

Its state always follows from the changes in its environment. A second copy of that state could only disagree with them.

**The whole way of 214 doesn't need a record either.** Such a record, often called a rollout, would be the only one about all five environments at once. But what somebody decides about them has a place: the order is in the channels, and the stop is a hold. The rest is a sum. It also has no clear end. If 215 comes out with the repair, `south` and `west` go straight from 213 to 215, and the rollout of 214 never ends unless a rule closes it. With a release after each merge, that can happen every day.

## The options

![The areas and their records with each option. In the first, work management has checks, release management has builds, releases, and publications, and change management has changes, holds, environments, and deployments. The second takes environments and deployments out of change management, into a new area. The third has a new area for checks, builds, publishing, and deploying. Work management keeps pulls there, release management keeps versions and channels, and change management keeps holds and all other changes.](./options.d2)

| Option | Records | Workflows | Verdict |
| --- | --- | --- | --- |
| **1. No new area** | None moves, and a deployment gets its state from its change | The same as today, for changes, attempts, releases, and publications | Recommended |
| **2. An area for deployments** | Environments and deployments move out. Targets, holds, and turns can't, because an account or a DNS zone needs them too | One more stands between the environment and the change. It starts the change, waits, and copies the result | A deployment and its attempt say the same, and a crash between the two makes them differ |
| **2b. The same, but a deployment is no longer a change** | Steps, ways back, reviews, permits, and holds exist there too | Those of changes and attempts exist a second time | Attempts from both areas could meet in one environment, because neither knows the turns of the other |
| **3. An area for the whole pipeline** | One run has the checks, the build, the publications, and the deployments of a merge | Builds and publications leave the release workflow, and checks leave the one for pulls | It joins what often happens apart, as the list below shows |

One pipeline fits when one merge leads to one version in one environment. In afakt's model, that's only one case:

- Two or more merges can go into one release.
- That release can wait a day before it gets into the next channel.
- Each environment and each destination can fail alone.
- Checks run before the merge too, and a library doesn't have an environment.

## What others separate

| Source | What it separates | What it means here |
| --- | --- | --- |
| Information Technology Infrastructure Library (ITIL), version 4, in [a list that quotes its guides](https://itsm.tools/34-itil-4-management-practices/) | Three practices. Change enablement is about risks, permission, and the schedule. Release management makes services and features available for use. Deployment management moves hardware, software, documentation, or anything else to live environments | It splits permission from the work itself, and a change in afakt has both. Its deployment management is about more than releases, like a change here |
| Requirements 12 and 13 of [FitSM-1](https://zenodo.org/records/17816613/files/FitSM-1_Requirements_V3.0.1.pdf) | Two processes. Release and deployment management is one, and change management the other | A lighter standard gets by without a process for deployments alone, but it cuts in another place. It asks for criteria before a deployment and a plan for its failure. The steps of a change have both |
| [Continuous delivery](https://continuousdelivery.com/implementing/patterns/) | Build a package once, and deploy it the same way everywhere. Deploying is a technical decision, and launching a feature is one for the business | A release and a deployment are two records. A channel never builds again |
| [Google's service for deployments](https://docs.cloud.google.com/deploy/docs/terminology) | A release, and a rollout for each release and target | Its rollout is afakt's deployment. For three targets, there are three, and the release connects them |
| [GitHub](https://docs.github.com/en/rest/deployments/deployments) | A deployment is a request to deploy a branch, tag, or commit, with statuses | It has no change to refer to, so the deployment has the statuses itself. By default, a success makes the earlier ones in the same environment inactive, except in production. There too, the end of one follows from the next |
| [`cdevents`](https://github.com/cdevents/spec/blob/7f00fa02bf47d98fe6e7df56632a3d47e3079e11/continuous-deployment.md), in its current draft | A deployment with one or more target rollouts. It fails if one of them fails | This is the record above all places that this proposal leaves out. Its events are for tools that don't share their records. afakt has them in one database |

ITIL and FitSM cut in different places, so neither gives the answer. In both, a change is something else than a release. The tools agree that a version and its arrival in one place are two records. Each option here keeps that.

The [measures](https://dora.dev/guides/dora-metrics/) from DevOps Research and Assessment (DORA) don't need another record either. An example is the time from a commit to production. afakt can count them from merges, changes, and attempts.

## Different products

**Publishing ends when a channel offers the release at its destination. Deploying begins when afakt writes the change for one environment.** The difference is who picks the version. If its users do, there's nothing to deploy.

A [product](../../engineering/architecture/project-management/products.md) has the releases and the environments. Its systems are only how it's built, so they never have a release or a deployment of their own.

| Product | Publishing | Deploying | Areas |
| --- | --- | --- | --- |
| Library | To a package registry | None. A product that uses it takes the new version with a pull | Work, release |
| Command-line tool | To a registry, or a list that the tool reads for its updates | None on other people's computers. On one that afakt manages, a change, or a record afterward if the tool updates itself | Work, release, and sometimes change |
| Service | To an image registry | A change for each environment | All three |
| Website | The finished pages go to storage | A change makes them the live site. [Cloudflare Workers](https://developers.cloudflare.com/workers/versions-and-deployments/) has the same two parts: versions, and a deployment that picks the ones that are live | All three |

With option 2, a library and most tools would have an area that's always empty. With option 3, their pipeline would lack its last part. Here, they don't have an environment, and that's all.

**Some hosts publish and deploy a website in one step.** The publication then does it, and afakt writes the change afterward. Because that step makes the site live, it waits for the holds on its environment too.

## What comes with a yes

These are details of the recommendation, and the operator doesn't have to answer each one:

1. **afakt works out the state of a deployment,** and never stores it. The [first row that fits](#states-of-a-deployment) counts.
2. **`halfway` becomes one of these states.** Today, `failed` promises the return of the deployment before it, and that's wrong for `north`.
3. **The order of environments stays in the channels.** An environment that has to go first follows a channel of its own. The channel of the others then has a condition about it. Within a channel, the order doesn't matter, so afakt goes by name, one at a time. It skips an environment that has to wait for something else, such as a hold.
4. **How long afakt watches a new deployment** is part of the check of its step. The procedure for deployments says it.
5. **The order of computers in an environment belongs to the program that deploys.** [Kubernetes](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/) replaces only a part of the copies at a time, and [Argo CD](https://argo-cd.readthedocs.io/en/stable/operator-manual/applicationset/Progressive-Syncs/) can update groups of applications in order. If afakt has to check each part, the change has a step for each.
6. **A preview of a pull has a change, but never a deployment.** The pull isn't a release. The environment of the preview shows which head runs there.
7. **The first step of a deployment checks the digest and the signature** of what it brings in.
8. **The page of a release shows where it runs.** For every other environment that follows its channels, it says why the release isn't there yet. That's a view, and afakt doesn't store it.

A [used-up budget](../../engineering/architecture/service-levels/budgets.md#hold-on-deployments) still leads to a hold. It keeps changes with a new release out of that environment, while the release and its publications go on. The design of service levels says when that happens.

### States of a deployment

| State | When |
| --- | --- |
| `ended` | A later change has brought another release in, or removed the product |
| `running` | An attempt has passed its last check in this environment, and hasn't gone back since |
| `halfway` | The newest attempt is `halfway` |
| `failed` | The newest attempt is `undone` |
| `starting` | An attempt is `running` |

Before the first attempt, there's a change and no deployment.

### Pages that change

Until now, the overviews of the workflows disagreed:

| Overview | What it said | Now |
| --- | --- | --- |
| [Changes](../../engineering/architecture/change-management/workflows/index.md#not-on-these-pages) | The order of computers and customers belongs to deployment management, a later design | Wrong. Both orders have a place already |
| [Releases](../../engineering/architecture/release-management/workflows/index.md#not-on-these-pages) | Deployments are a part of change management, and may get a design of their own | The first half is right |
| [Incidents](../../engineering/architecture/incident-management/workflows/index.md#not-on-these-pages) | A deployment is a change like any other, and nobody has decided about an area | The first half is right |
| [Problems](../../engineering/architecture/problem-management/workflows/index.md#not-on-these-pages) | Nobody has decided about builds, checks, and deployments | This page is the proposal |

These lines link to this proposal now, and say the same.

After a yes, one pull request adds the details to [environments](../../engineering/architecture/change-management/environments.md), [publishing](../../engineering/architecture/release-management/publishing.md), and the workflows of both areas. The overviews then give the answer without a link to this page. The [term](../../terms/deployment.md) keeps its meaning.

## An earlier design

An earlier design of afakt gave deployments states and a workflow of their own. Nobody built it. This is what becomes of its parts:

| Part | Now |
| --- | --- |
| One release in one environment | Taken |
| It belongs to a service and an operator, who has a duty to deploy | Dropped. A product has the environment, and afakt opens the change by itself |
| The states `pending` and `rejected`, with an admission before the start | The conditions of a change for its start |
| The admission checks the signature and the origin | Taken, as the first step |
| The admission looks at the budget | Taken, as a hold |
| `deploying`, `live`, `failed`, and `superseded` | `starting`, `running`, `failed`, and `ended`, but worked out from the changes |
| `rolled_back`, and an old deployment that's `live` again | Dropped. Going back later is another deployment with a change of its own |
| `retired`, with a rule for the data | `ended`, after a change that removes the product. If a step deletes data that nobody can bring back, the operator decides |
| A [canary](https://sre.google/workbook/canarying-releases/), which is a trial with a part of the service, compared with the rest | A step for a part of the users. The comparison comes later, with the first service that has enough requests for it |
| Regular checks of what runs | The checks of the environment, and the comparison by its integration |
| Scans against a profile for security | Dropped. No environment has such a profile. A scan can be one of the checks of an environment |
| A register of all deployments | Dropped. The records in afakt's database are the register |

## The question

**Do building, checking, and deploying stay in the areas that have them, without a new one?**

The recommendation is yes.

- **After a yes,** the details go into the pages, and nothing moves.
- **After a no,** option 2 is the next best. Environments and deployments then leave change management, and the new area needs a design of its own before anybody builds deployments.

The answer would have to change if something could happen to a deployment without a change in its environment.
