---
type: RFC
title: The integration service
description: Proposed how events from a forge become reads, who may call the forge and when, and what the operator sees when that fails.
x-afakt-id: 01mb1wabqhe8abdafhhs6c4ntw
x-afakt-label: RFC-0012
x-afakt-rfc-status: retired
x-afakt-rfc-outcome: completed
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T21:46:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-29T21:46:00Z"
tags: [github, integrations]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The integration service

The operator approved this design. It's now in the architecture, and only those pages get updates:

| Part of the proposal | Page |
| --- | --- |
| The summary, the parts and their records, the needs and systems, what the operator sees, the requirements, and the questions | [The integration service](../../../engineering/architecture/project-management/integration-service/index.md) |
| How an event becomes an entry, the service's tables, and who writes what | [Intake and lists](../../../engineering/architecture/project-management/integration-service/intake.md) |
| The forge port, the limiter, the credentials, the errors, the facts about GitHub, and the schema of the webhook secret | [Calls to the forge](../../../engineering/architecture/project-management/integration-service/calls.md) |
| The pull requests with their tests, and what's left for later | [Order of work](../../../engineering/architecture/project-management/integration-service/steps.md) |
| What changes elsewhere | Each page that it named, such as the [workflows of project management](../../../engineering/architecture/project-management/workflows/index.md), the pages about [GitHub webhooks](../../../engineering/architecture/github-webhooks/index.md), and those about [secrets](../../../engineering/architecture/secrets/index.md) |
