---
type: Index
title: Secrets architecture
description: How afakt creates, keeps, uses, and replaces secrets, for people and agents who build it.
status: draft
updated: "2026-12-23"
tags: [afakt, secrets, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secrets architecture

These pages describe how the first version of afakt creates, keeps, uses, and replaces credentials for model vendors and GitHub. Nobody has built it yet. [Later](#later) lists what it leaves out.

## The whole in five minutes

![A person uses afakt secret, which calls the secrets service in afakt server. The service starts a secret provider, which runs the vendor's tool and returns a new or checked value. Values go into the secret store, and records into the database. The service lends one version to the LLM gateway, which adds the credential to a workload's model request. As a proposal, afakt with the option for local workloads gets an image token.](./overview.d2)

- **A secret has a [type](types.md) and a name,** such as `codex-login` and `codex-primary`.
- **A [secret provider](providers.md) creates it.** The server starts this small program for `afakt secret create codex-login codex-primary`. It runs the vendor's own sign-in or asks for a key, and checks the value.
- **The value goes into a [store](stores.md),** the system's keychain or encrypted files on a Linux server. The database has everything else.
- **The LLM gateway uses it.** For each launch, it gets a [grant](access.md#grants), and adds the credential to requests that have already left the workload. An agent never sees a secret.
- **The server [refreshes](rotation.md) a Codex or `agy` sign-in,** and stores each new version before anyone uses it.
- **Private images need a [token](access.md#tokens-for-private-images) (proposed).** The server makes one for each pull from the key of a GitHub App. Nobody has tested whether GitHub's registry accepts it.
- **Only `afakt secret reveal` shows a value (proposed).** It [requires](access.md#reveal) a fingerprint or a password each time.

[Failures](failures.md) covers what goes wrong, and [Exposure](exposure.md) what a break-in gives an attacker. [afakt-secret(1)](../../../../reference/commands/afakt/afakt-secret.1.md) describes the commands. `af`, the command for agents, has none of them.

## Where it runs

`afakt server` runs as the person's own user, in the login session whose keychain it uses. That's a LaunchAgent on macOS and a user service on Linux. On Windows, it starts with the session. Providers and vendors' tools are child processes of the server. A workload is a virtual machine without any route to the management API.

The server has to be running, because `afakt secret` never opens the store itself. The audit log would miss that. From another machine, a person runs the command [over SSH](access.md#reaching-the-server).

## What's settled

Decisions exist only for these points. Treat everything else on these pages as a proposal. The mark (proposed) shows the choices to look at first.

- Secrets have types, and each type has a provider binary of its own.
- The types for models have their names, and so do the gateway's LLM providers. A gateway profile pairs one of those with a secret.
- Values go into the system's keychain, behind an interface that other stores fit too.
- The vendor's own tool makes each model request, also for a check.
- Each grant has an audit entry, and a model request points to its grant.
- The first version runs one server, and images with agents in them are private.
- The command group is `afakt secret`.

## Names

- **`create TYPE NAME` (proposed),** not `create PROVIDER NAME`. Both have the same name, and `kubectl create secret` takes a type.
- **`reveal` (proposed),** not `decrypt`, because the caller has nothing encrypted, unlike with `aws kms decrypt`. `read`, as in `op` and `vault`, is too close to `view`. `op` has a `--reveal` option.
- **`list`, `view`, `update`, `rotate`, `delete` (proposed),** not `get`, `describe`, or `edit`. `gh` has the first two, and `aws secretsmanager` the others.
- **Secret provider (proposed),** not credential helper as in Docker and Git. Kubernetes has [credential providers](https://kubernetes.io/docs/tasks/administer-cluster/kubelet-credential-provider/). A provider on these pages is this program, unless they say LLM provider. Anthropic, OpenAI, and Google are vendors.
- **Lock (proposed),** not lease. In Vault, a lease is the time for which a credential is valid.

## Later

The first version is complete without these.

- **1Password Connect** as a store, for more than one server. Locks then need an end time.
- **Image tokens for a worker,** over its link to the server. The first agent run has no worker.
- **Apps for the forge.** GitHub doesn't let an account approve its own pull request, so authors and reviewers need one each.
- **Other types,** such as webhook secrets, telemetry headers, signing keys, and keys for usage reports.
- **Large values on Windows,** split into parts, so that a Codex sign-in fits there.
- **`reveal` on remote servers and on Windows.** That needs a passkey or Windows Hello.
- **Sign-in to the API.** After that, `afakt secret` works from another machine without SSH, and the web UI can manage secrets.
