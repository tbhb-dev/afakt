---
type: RFC Page
title: Calls to the forge
description: The forge port, the limiter that holds calls back, the credentials and their refusals, and the facts about GitHub that they rest on.
x-afakt-id: 01mb1wabrrf2vahzd89f7fe9g1
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T21:46:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [github, integrations]
sidebar: {label: Calls, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Calls to the forge

All calls to a forge use [one port](../../engineering/architecture/project-management/workflows/common-rules.md#who-calls-the-forge). The adapter for GitHub alone knows GitHub's terms and limits. A stand-in takes its place in tests, and answers as GitHub does, also when GitHub refuses. The calls run in the server (proposed), where one limiter sees them.

## The port's reads

The port grows with its callers. Following a pull request takes these reads first:

| Read | Gives |
| --- | --- |
| A repository | Its ID, name, and default branch |
| A pull request | Its state, head, target branch, and merge |
| The pull requests that are open, and those that are over and changed since a time | The [lists of the comparison](../../engineering/architecture/project-management/workflows/compare/requests.md#what-it-asks-for). The second part finds a pull that opened and merged between two comparisons |
| The checks of a commit | Check runs, check suites, and statuses, each with its App |
| The merge queue entry of a pull request | Its state, its position, and the commit that the queue tests |
| The rules of a branch | The checks that it requires, each with the App that it has to come from, if the rule has one |

Each method takes the installation, and returns either a result or one of the [errors below](#errors). Rate numbers and tokens stay inside.

## The limiter

A limiter inside the port serves one installation. Before a request to GitHub, the adapter gets either “go” or “not before” a time from it.

It holds these:

- **Calls left,** and when they start over, from the headers of each answer. REST and GraphQL count apart.
- **One request at a time,** because GitHub [asks for that](../../../../../constraints/github-requests-one-after-another.yaml). Writes are at least one second apart.
- **Limits for a minute and an hour,** such as for [new content](../../../../../constraints/github-content-limit.yaml).
- **A [breaker](../../engineering/architecture/fdir/resilience.md#circuit-breakers).**
- **A refusal** of the credentials.

**Who goes first:**

1. Calls that a merge or a person waits for: those of pull, build, and change workflows, and of Write.
2. The comparison, and the reads for what it found. It's what finds everything that an event missed. Those reads stop when less than a tenth of the hour's calls remains, because events that intake dropped can come back through them.
3. Reads after events. Their share is at most half of the calls of an hour and 300 a minute, as [Receiving](../../engineering/architecture/github-webhooks/receiving.md#calls-to-github) proposes. They also stop when less than a quarter of the hour's calls remains. An entry that waits for this share doesn't hold up the others.

**A caller waits for its turn, but never for a limit.** With another request still open, the limiter holds the next caller for up to five seconds. If a limit, the breaker, or a refusal is in the way, it answers at once with the time, and the [workflow keeps that time](../../engineering/architecture/project-management/workflows/common-rules.md#who-calls-the-forge).

**After a restart,** the limiter doesn't know the limits until the first answer. The count of reads after events starts at zero, so a flood right after a restart can use more than half. The floor of a quarter still keeps calls for merges. The limiter assumes [one server](../0004-server-on-kubernetes/index.md). More than one would need it in the database, which this RFC doesn't design.

## Credentials

| Credential | Belongs to | Kept in |
| --- | --- | --- |
| The private key of the GitHub App | Forge connection | The [store for secrets](../../engineering/architecture/secrets/index.md), with the type [`github-app`](../0010-secret-types/types.md#fields-of-each-type) |
| The webhook secret | Forge connection | The [store for secrets](../../engineering/architecture/secrets/index.md), with the new type `github-webhook-secret` |
| An installation token, which [works for one hour](../../../../../constraints/github-token-one-hour.yaml) | Installation | The server's memory. Never in a record, a log, or a workflow's history |

**Both secrets belong in the store** (proposed). The App's ID and key make a secret of the type `github-app`, which [RFC-0010](../0010-secret-types/index.md) defines. For the webhook secret, `github-webhook-secret` is a new type with one field, `secret`. Following [the rules for the App and its secret](../../engineering/architecture/github-webhooks/index.md#app-and-secret), afakt refuses fewer than 32 characters. No entry in a workload's spec takes this type, and the file `schema/github-webhook-secret.json` beside this page is its schema. With a [grant](../../engineering/architecture/secrets/access.md#grants), the secrets service hands each value to the receiver or the port (proposed). A rotation [deletes the version before](../../engineering/architecture/secrets/rotation.md#versions) and ends its grants. The receiver's grant for a webhook secret is the one exception. It lasts one more day, so events still pass while GitHub signs with the old value. Deleting the secret ends that grant at once, and so does a restart of the server (proposed).

**A connection's record has the names of its secrets, and never their values.**

Its address never changes. afakt also refuses a secret for it with another App ID than the first one had. Otherwise one edit would send a signed statement to another host. The adapter uses HTTPS only, and it doesn't send a credential along with a redirect, because the redirect could lead to a host other than the forge that the operator put into the connection's record.

**A workload's spec can refer to the App's secret too.** [Credential brokering](../0009-credential-brokering/signing.md#gitpush) uses the type `github-app` for a push. The key stays outside the workload, and each entry says which repository it covers. A token of the port never leaves the server. Brokering requests its own for a workload, only for the repositories of an entry. Reads get less: the port requests a token with read permissions only. Opening a pull request is the first write, the [`OpenPull` step of a build](../../engineering/architecture/work-management/workflows/build/activities.md#activities). Its token can write contents and pull requests, for that one repository (proposed).

## Errors

The adapter tells the cases apart by the status, the headers, and the message of an answer. The first pull request records real answers for the stand-in.

| What GitHub does | What the port does | What the caller gets |
| --- | --- | --- |
| Refuses an installation token | Requests a new one, and tries once more | Nothing, if that works |
| Refuses the key of the App | Marks the connection, and stops the calls of all its installations | Refused |
| Refuses the new token too, or has suspended or removed the installation | Marks the installation | Refused |
| Refuses, because the App lacks a permission | Nothing more | Not allowed, with the permission's name if GitHub says it |
| Says that there's no such record | Nothing more | Not found, and Read then [checks the repository](../../engineering/architecture/project-management/workflows/read/index.md#moves) |
| Allows no more calls for now | Stops calls until the time in the answer. Without one, for a minute, and longer after each further refusal | Not before that time |
| Doesn't answer, or fails on its side | Counts toward the breaker | Not before a time |

**The port tries a refused key or installation again every ten minutes,** and removes the mark once it works. A new key clears it. If somebody restores an installation on GitHub, it comes back without a step in afakt, and the calls that waited for it go on. When a mark goes, the integration service wakes the workflows of each integration that used it, and they leave `locked-out` (proposed). GitHub also refuses a good key when the server's clock is wrong, because the signed statement has times in it. If the `Date` header of the answer is more than a minute off, the refusal says so. A missing permission isn't a refusal of the credentials: the other calls go on, and the integration shows what's missing.

## Facts about GitHub

| Fact | Source |
| --- | --- |
| A GitHub App reads the rules of a branch with read access to metadata, which every App has. A required check can have the ID of the one App that it has to come from. Without one, any source counts | [Rules for a branch](https://docs.github.com/en/rest/repos/rules#get-rules-for-a-branch) |
| Pull request events report that a pull request entered or left the merge queue | [Webhook events](https://docs.github.com/en/webhooks/webhook-events-and-payloads#pull_request) |
| GraphQL has an entry in the merge queue, with its commit. It has a [budget of points](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api) of its own | [GraphQL reference](https://docs.github.com/en/graphql/reference/pulls#mergequeueentry) |

**Nobody has tried these with afakt yet:**

- What the rules address returns for a branch with only classic branch protection, which has an address of its own.
- Which permissions the query for the merge queue needs.
- Whether the commit of a queue entry is the one that the queue's checks run on.

**The queue can rebuild its commit** without an event for the pull request, for example when an entry ahead of it leaves. A check then arrives for a commit that no record has. If a pull of that repository is in the queue, Read reads the queue entries again (proposed).

afakt reads the rules of each target branch with an open pull during the comparison, on top of the [daily read](../../engineering/architecture/project-management/workflows/compare/requests.md#rules-of-the-target-branches), and the record of the branch keeps the required checks (proposed). For each check, it has one App or says that any source counts.

**Unknown isn't none.** If GitHub refuses that read, or the answer has no rule, the record says that the required checks are unknown (proposed). An empty answer counts that way until somebody has tried classic branch protection. afakt never reads unknown as no checks, and the forge still enforces its own rules at a merge.
