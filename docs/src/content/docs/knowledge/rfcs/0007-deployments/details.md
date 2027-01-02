---
type: RFC Page
title: Deployment details
description: How the recommended design handles deployment states, the order of environments, and different products.
x-afakt-id: 01mba0269jecev4hgzzzgb0n53
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-02T01:27:26Z"
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Deployment details

## States of a deployment

afakt derives the state from the changes in the environment. The first matching row applies.

| State | When |
| --- | --- |
| `ended` | A later change brought in another release or removed the product. |
| `running` | An attempt passed its last check in this environment and hasn't gone back since. |
| `halfway` | The newest attempt is `halfway`. |
| `failed` | The newest attempt is `undone`. |
| `starting` | An attempt is `running`. |

Before the first attempt, only the change exists. The `halfway` state covers an attempt whose way back also failed. A `failed` deployment leaves any previous deployment in place.

## From a channel to an environment

An environment that must go first follows its own channel. Before the next channel offers the release, it checks the result in that first environment. Within a channel, afakt goes by name, one environment at a time, and skips any that have to wait. If an environment uses up its service level budget, a hold can stop deployments there while the release and its publications go on. [Service level budgets](../../engineering/architecture/service-levels/budgets.md#hold-on-deployments)

Each deployment starts with a check of the artifact's digest and signature. Follow the deployment procedure for how long to watch the new deployment. Inside the environment, the deployment program sets the order of computers. If afakt must check each part, the change has a step for each. [Kubernetes Deployments](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/) and [Argo CD Progressive Syncs](https://argo-cd.readthedocs.io/en/stable/operator-manual/applicationset/Progressive-Syncs/)

A pull preview has a change and an environment that shows the head it runs. Deployments are for releases. The release page shows where a release runs and why it has yet to reach the other environments that follow its channels. afakt derives that view from the existing records.

## Different products

Publishing ends when a channel offers the release at its destination. Deploying starts when afakt writes a change for an environment. Users who choose when to take a release do that work themselves. Releases and environments belong to the product. Its systems describe how to build it. [Products](../../engineering/architecture/project-management/products.md)

| Product | Publishing | Deploying |
| --- | --- | --- |
| Library | Publish to a package registry. | A product that uses the library takes a new version with a pull. |
| Command-line tool | Publish to a registry or an update list. | On computers afakt manages, a change installs the release or records a self-update afterward. Users manage updates on their own computers. |
| Service | Publish to an image registry. | A change brings the release into each environment. |
| Website | Publish the finished pages to storage. | A change makes the pages live. |

If a provider publishes a website and makes it live in one step, the publication waits for the environment's holds. afakt records the change afterward.

## What other models separate

The Information Technology Infrastructure Library distinguishes change enablement, release management, and deployment management, while FitSM groups release and deployment management into one process and gives change management a process of its own. The services split the records by target. Google records a rollout for each release and target, and Cloudflare Workers distinguishes versions from deployments that make them live. In afakt, the records are distinct too. A change records the work in the environment. [Service management practices](https://itsm.tools/34-itil-4-management-practices/), [FitSM-1 requirements 12 and 13](https://zenodo.org/records/17816613/files/FitSM-1_Requirements_V3.0.1.pdf), [Google's deployment service](https://docs.cloud.google.com/deploy/docs/terminology), and [Cloudflare Workers](https://developers.cloudflare.com/workers/versions-and-deployments/).
