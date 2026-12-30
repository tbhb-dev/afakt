---
type: RFC Page
title: What changes elsewhere
description: Each sentence of today's pages that this proposal replaces, and what takes its place.
x-afakt-id: 01mb1wabswes8ajgpz775g0tb8
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T21:46:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [github, integrations]
sidebar: {label: Changes, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# What changes elsewhere

After approval, the pages change in the same way.

| Page | It says | It should say |
| --- | --- | --- |
| [Workflows](../../engineering/architecture/project-management/workflows/index.md) | The credentials, the limits for calls, and an outage all belong to the integration | Credentials belong to the connection and the installation, and limits and outages to the installation |
| [Workflows](../../engineering/architecture/project-management/workflows/index.md) | One workflow can keep to one request after the other | The [limiter](calls.md#the-limiter) keeps to it. That covers each workflow and integration of an installation |
| [Common rules](../../engineering/architecture/project-management/workflows/common-rules.md#who-calls-the-forge) | An adapter never waits by itself | It never waits for a limit or an outage. It can wait some seconds for its turn |
| [Common rules](../../engineering/architecture/project-management/workflows/common-rules.md#who-calls-the-forge) | The integration's record says that the forge refused the credentials | The connection or the installation says so |
| [Common rules](../../engineering/architecture/project-management/workflows/common-rules.md#who-calls-the-forge) | The port refuses every call with refused credentials, and new credentials remove the note | The port makes one try every ten minutes, and a try that works also removes the mark |
| [Faults](../../engineering/architecture/work-management/faults.md#faults) | No merge starts until the operator has new credentials | No merge starts until a call with them works again |
| [Read](../../engineering/architecture/project-management/workflows/read/index.md#moves) | Read writes the time of a refusal to the integration | The port writes it to the connection or the installation |
| [Read](../../engineering/architecture/project-management/workflows/read/index.md#moves) | A new event gives a waiting entry a new time | It raises the entry's [generation](intake.md#the-services-own-tables) |
| [Read](../../engineering/architecture/project-management/workflows/read/index.md#moves), [Comparison](../../engineering/architecture/project-management/workflows/compare/index.md#moves), and [Write](../../engineering/architecture/project-management/workflows/write/index.md#moves) | `locked-out` ends when the operator has set new credentials | It ends when the port removes the mark, with or without new credentials, and the integration service wakes the workflow |
| [Comparison requests](../../engineering/architecture/project-management/workflows/compare/requests.md#rules-of-the-target-branches) and [its faults](../../engineering/architecture/project-management/workflows/compare/faults.md) | The rules of the target branches come once a day, and a removed rule shows up to a day later | Those reads stay, and each comparison also reads them for every target branch with an open pull |
| [Receiving](../../engineering/architecture/github-webhooks/receiving.md#calls-to-github) | Reads because of webhooks get a share of the calls | The share stays, and those reads also stop when less than a quarter of the calls remains |
| [Types of secrets](../../engineering/architecture/secrets/types.md#types) | Doesn't list a type for the secret of a webhook | `github-webhook-secret` is a new type |
| [Access to secrets](../../engineering/architecture/secrets/access.md#who-can-do-what) | No part of the server uses the secrets of a forge | The receiver uses the webhook secret, and the port uses the App's key |
| [App and secret](../../engineering/architecture/github-webhooks/index.md#app-and-secret) | The webhook of a private GitHub App delivers the events | A webhook of the organization delivers them, and the App is for the calls |
| [App and secret](../../engineering/architecture/github-webhooks/index.md#app-and-secret) | At first, the webhook secret comes from the server's configuration | No server gets a real one that way. It's in the secret store first, with the type `github-webhook-secret` |
| [Common rules](../../engineering/architecture/project-management/workflows/common-rules.md) and [Integrations](../../engineering/architecture/project-management/integrations.md#edits-from-outside) | Somebody who opens an issue makes a new work item, and a stranger's waits for a person | A stranger's makes none by default, until a design of request management says what it becomes |
| [Grants](../../engineering/architecture/secrets/access.md#grants) | Every grant ends when its secret gets a new version | The receiver's grant for the old webhook secret lasts one more day |
| [Translation](../../engineering/architecture/github-webhooks/translation.md) | Each event has the installation's ID, and the operator selects the events in the App's settings | Events from an organization's webhook don't say which installation they belong to, and the operator selects the events in the webhook's settings |
| [Receiving](../../engineering/architecture/github-webhooks/receiving.md#calls-to-github) | afakt drops the events of repositories and installations that the operator hasn't added | The repository alone decides, because an event from such a webhook doesn't include an installation |
| [Faults](../../engineering/architecture/work-management/faults.md#alarms) | The alarm ends when a call to that system with afakt's credentials succeeds | It ends when a call for that connection or installation succeeds |

The words of the requirement on refused credentials change in this pull request, from “its calls to that system” to the calls that use those credentials, with one try every ten minutes. A new case checks that work goes on after such a try.
