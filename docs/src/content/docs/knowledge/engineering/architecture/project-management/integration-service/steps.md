---
type: Architecture
title: Order of work
description: The pull requests that build the integration service up to following a pull request, with their tests and the work for later.
x-afakt-id: 01mb1wabsdftcawzzrn342me8c
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T21:46:00Z"
tags: [afakt, architecture, github, integrations]
sidebar: {label: Order of work, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Order of work

The first goal is that afakt follows a pull request on GitHub. Its record changes with a new head, a check, a queue entry, or a merge, also if the webhook never arrives.

## Pull requests

| # | What it adds | Needs | Proof |
| --- | --- | --- | --- |
| 1 | The port, the reads of the [table](calls.md#the-ports-reads), tokens, errors, and the stand-in | A test App on GitHub, to record its answers | The stand-in's answers match recorded ones, and one run reads a real pull request |
| 2 | The limiter | 1 | Properties: an installation never has two requests at once or a call before its time, and calls for merges stay while events flood |
| 3 | Intake and the list to read | The tables of connections, installations, integrations, and repositories | A server that ends at each point still reads every entry once it's back |
| 4 | Read of pulls and checks | 3, and the tables of pulls and checks | With the stand-in, the records show a pushed commit and a finished check |
| 5 | Comparison, for pulls | 4 | The test drops each event, also those of a pull that opens and merges between two comparisons, and the records still match within 15 minutes |
| 6 | Queue entries, merges, and required checks | 5 | A pull that merges through a queue has its tested commit, and the branch has its required checks |
| 7 | Opening a pull request: find one by its source branch or open one, and switch on [merging by the forge](../../work-management/workflows/pull/merges.md#merges-by-the-forge) | 1, and `github-app` from [RFC-0010](../../../../rfcs/0010-secret-types/index.md) | With the stand-in, the pull request has automatic merging on, a lost answer never leads to a second one, and afakt takes only its own account's pull from the same repository |

Each one also adds the fault pages for its code, and points the alarms to them.

**Steps 1 to 5 record every pull request of the afakt repository,** before any workflow handles one. That use comes first.

The receiver reads its secret from a file at first. Only a test value belongs there. A later pull request replaces that setting with a `github-webhook-secret` from the store, on top of the secret types of [RFC-0010](../../../../rfcs/0010-secret-types/index.md). That pull request comes before the first real delivery, so no server ever takes an event from GitHub with a secret in a file, and it also comes before [the way in from the internet](../../github-webhooks/index.md#the-way-in-from-the-internet) opens.

Pull requests 1, 2, and 7 don't need the model's tables, which lets 1 and 2 start right away. The first build through afakt needs 7, which waits only for 1 and the `github-app` type. Each one is small enough for one review.

## Later

- **Write,** which needs change events from the outbox.
- **Reviews, comments, and issues.** A stranger's issue arrives as a request first, and becomes a work item only once somebody accepts it. The design of request management says how.
- **Version history of project and work records,** a design of its own. A read then has to hand over the full text of a description at each change, and not only that it changed (proposed).
- **Conditional requests.** GitHub doesn't count an answer that says nothing changed, which makes comparisons cheaper.
- **A second forge,** which needs only another adapter.
