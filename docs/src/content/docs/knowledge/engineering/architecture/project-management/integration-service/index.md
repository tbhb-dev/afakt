---
type: Architecture
title: The integration service
description: How events from a forge become reads, who may call the forge and when, and what the operator sees when that fails.
x-afakt-id: 01mb29s60vfqxt57zsbh3qpxpb
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T21:46:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-29T21:46:00Z"
tags: [afakt, architecture, github, integrations]
sidebar: {label: Overview, order: 0}
x-afakt-relations:
  describes:
    - ../../../../../../../systems/integration-service.yaml
    - ../../../../../../../requirements/server/integration-service/event-kept.yaml
    - ../../../../../../../requirements/server/integration-service/calls-kept-for-merges.yaml
    - ../../../../../../../requirements/server/integration-service/required-checks.yaml
    - ../../../../../../../requirements/server/integration-service/refused-credentials.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The integration service

This page describes a plan. **afakt hasn't built any of it.** [Receiving](../../github-webhooks/receiving.md) describes the receiver of webhooks, a separate piece of work.

## Summary

The [integration service](../integrations.md) keeps afakt's records and a forge in step. The pages on [its workflows](../workflows/index.md) say how it reads, compares, and writes. This page and the ones beside it have the parts around them.

1. **One reader takes in the events.** It confirms an event only after the database has the entry for the read.
2. **One limiter for each installation sets when a call may go out.** Every caller asks it first, whichever workflow it's in. It counts REST and GraphQL apart.
3. **The port records a refusal of the credentials next to the credential.** A refused key of the App goes on the forge provider, and a refused or suspended installation on the connection.
4. **Each integration keeps one workflow of each kind.** The limiter, not the workflow, keeps the calls of two projects apart.
5. **The first use is to follow a pull request.** afakt records its head and checks, with its entry in the merge queue and the checks that its target branch requires.

## The parts

![An external event goes from the receiver to NATS. Intake, in the integration service, reads it and adds an entry to the list to read in the database. Read, Comparison, and Write, and also the workflows of work and change management, call the forge only through the forge port. A limiter for each installation in that port makes calls wait when they have to. Changes to records go through the work service.](./parts.d2)

| Part | What it does | Page |
| --- | --- | --- |
| Intake | Turns an external event into an entry on the list to read | [Intake](intake.md) |
| Lists and cursors | Keep what's still to read or to send, and how far each comparison got | [Intake](intake.md#the-services-own-tables) |
| Forge port | The one way to a forge, with an adapter for GitHub and a stand-in for tests | [Calls](calls.md) |
| Limiter | Holds back a call that the limits or a refusal don't allow | [Calls](calls.md#the-limiter) |
| Workflows | Read, compare, and write | [Workflows of project management](../workflows/index.md) |

The records that say where to call, and with what, come from the model of [project management](../integrations.md):

| Record | What it has | Who it belongs to |
| --- | --- | --- |
| Forge provider | The kind and address of the forge, an external ID, and the names of two secrets: one with the GitHub App's ID and key, and one for its webhooks | The server |
| Connection | The ID of GitHub's installation, its account, and its limits for calls | A forge provider |
| Integration | One connection, and a list of repositories | A project |

**A provider is unique by the forge's address and its external ID together.** The external ID is the forge's ID for the program that afakt acts as there, such as the ID of a GitHub App. So a server can have two GitHub Apps at one address, but one address has only one kind of forge. [Parts of an integration](../integrations.md#parts-of-an-integration) says why the secret has the App's ID too.

A repository belongs to one integration. An event from it then has one project, and one connection makes every call about it.

**Adding a repository finds its connection by the connection's ID at the forge, among all providers at the address.** On GitHub, that's the installation's ID. GitHub gives each installation an ID of its own, but no constraint of the database says so. If two providers at the address have a connection with the same ID, the add fails.

**The events come from a webhook of the organization,** not from the webhook of the App, which stays off. Its secret is the one of the forge provider. GitHub has such webhooks for organizations only. It offers [each event that afakt reads](../../github-webhooks/translation.md) [there too](https://docs.github.com/en/webhooks/webhook-events-and-payloads). The App is for the calls.

## Needs and systems

The design rests on these records:

| Record | What it has to do with this |
| --- | --- |
| [Integration service](../../../../../../../systems/integration-service.yaml) | The system that this designs |
| [Server](../../../../../../../systems/server.yaml) | Runs it |
| [Work service](../../../../../../../systems/work-service.yaml) | Changes the records that Read brings in |
| [afakt keeps running](../../../../../../../needs/keeps-running.yaml) | Work goes on after lost events and outages |
| [Finished work is right](../../../../../../../needs/trust-finished-work.yaml) | A merge waits for the checks that the branch requires |

## For the operator

A command and a screen show these for each integration (proposed):

- **How old each copy is:** the time of the last comparison of each repository that succeeded.
- **What failed:** the entries of both lists that afakt set aside.
- **Refusals:** which key or installation the forge refuses, and since when.
- **What intake dropped,** counted by reason.

Alarms tell the operator about problems that nobody would see in time. One is for [refused credentials](../../../../../../../alarms/outside-credentials-refused.yaml). Another is for [a comparison that fails again and again](../../../../../../../alarms/comparison-fails.yaml), and the last for [webhooks that don't arrive](../../../../../../../alarms/github-webhooks-missing.yaml). Fault pages come later: the rules for records want each one to point to the code that handles it, so the [order of work](steps.md) adds them with that code.

## Requirements

- [Bring in a change whose event didn't arrive](../../../../../../../requirements/server/integration-service/missed-events.yaml)
- [Link a record to the original](../../../../../../../requirements/server/integration-service/link-to-origin.yaml)
- [Stop the calls with refused credentials](../../../../../../../requirements/server/integration-service/refused-credentials.yaml)
- [Keep changes while the outside system is down](../../../../../../../requirements/server/integration-service/outside-system-down.yaml)
- [Read what an event is about, also after a restart](../../../../../../../requirements/server/integration-service/event-kept.yaml)
- [Keep calls for merges and writes](../../../../../../../requirements/server/integration-service/calls-kept-for-merges.yaml)
- [Know which checks a target branch requires](../../../../../../../requirements/server/integration-service/required-checks.yaml)

## Pages

- [Intake](intake.md) follows an event to the list, and names the service's tables and what it may write.
- [Calls](calls.md) covers the port, the limiter, the credentials, the errors, and the facts about GitHub behind them.
- [Order of work](steps.md) lists the pull requests with their tests, and what's left for later.

## Settled questions

The operator approved these answers with the design.

| # | Question | Answer |
| --- | --- | --- |
| 1 | Where do the limits, the one call at a time, and the breaker live? Projects can share a connection, and workflows of other areas call the forge too | In a [limiter for each installation](calls.md#the-limiter), inside the port. The other way, one workflow for each installation that makes all calls, would send the work of every area through one queue |
| 2 | Does the limiter keep its state in memory, or in the database? | In memory, because the server runs once for each database. Refusals are in the database. After a restart, the limiter reads the limits again from the first answer |
| 3 | Does afakt learn of a changed branch rule from an event, or by reading? | By reading, with each comparison. A lost event then doesn't matter, and the receiver doesn't need further event types |
| 4 | Does the adapter use GitHub's GraphQL API? | Yes, for the merge queue. GitHub's REST API doesn't list it |
| 5 | May a server have two GitHub Apps on the same address? | Yes, each with its own provider, because [two organizations need two private Apps](../../github-webhooks/index.md#app-and-secret). A repository is then unique by the forge's address and its ID, not by its provider, and an event still points to one |
