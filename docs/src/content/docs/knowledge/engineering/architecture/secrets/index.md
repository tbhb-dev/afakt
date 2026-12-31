---
type: Index
title: Secrets architecture
description: How afakt creates, keeps, uses, and replaces secrets, for people and agents who build it.
status: draft
updated: "2026-12-31"
tags: [afakt, secrets, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secrets architecture

These pages describe how the first version of afakt creates, keeps, uses, and replaces credentials for model vendors and GitHub. [Later](#later) lists what it leaves out.

The server keeps secret records and audit entries in the database, and values in the macOS keychain, or encrypted in the database with a [key file](stores.md#linux-server). It [creates secrets](access.md#creating-a-secret) through its Unix socket. When a workload uses an `agy` or Codex sign-in close to expiry, the server [renews it](rotation.md) and saves a new version.

## The whole in five minutes

![afakt secret calls the secrets service in afakt server. The service calls a secret provider in the server, which runs the vendor's tool. Values go into the secret store, and records into the database. It lends one version to the LLM gateway, which adds it to a model request that a workload sends through its proxy. For a workload's entry, the service gives the value to the supervisor, which passes it to the proxy. There, it goes into matching requests to the site.](./overview.d2)

- **A secret has a [type](types.md) and a name,** such as `codex-login` and `codex-primary`.
- **A person gets the value from the vendor,** with the vendor's own sign-in in their terminal, or as a key. Then they give it to afakt.
- **A [secret provider](providers.md) cleans and checks it.** That's Go code in the server, one package for each type. It never talks to the person.
- **The value goes into a [store](stores.md),** the system's keychain, or the database itself, encrypted under a key from a file. The database has everything else.
- **Through an entry of [`credentials`](../../../rfcs/0009-credential-brokering/index.md), a workload can use a secret** (planned). In the [first version](../../../rfcs/0019-workload-trust-boundary/steps.md#the-first-version), that's a stored `github-token` for GitHub's API. From the server, its value goes to the supervisor and on to the workload's proxy, which adds it to matching requests. afakt doesn't put it into the guest.
- **Some secrets never leave the server.** Those are model accounts and signing keys, as well as the keys of GitHub Apps. For models, the LLM gateway gets a [grant](access.md#grants) for each launch, or for an instance without an agent, and adds the credential to requests that have already left the workload.
- **The server [renews](rotation.md) a used `agy` or Codex sign-in** and saves the new version before the gateway uses it.
- **Private images use a [token](access.md#tokens-for-private-images) that stays in the server.** On a Mac, the server downloads afakt's private image on `POST /api/v1/image-pulls` and checks its signature each time. No command or worker receives the token.
- **Only `afakt secret reveal` shows a value (proposed).** It [requires](access.md#reveal) a fingerprint or a password each time.

[Failures](failures.md) covers what goes wrong, and [Exposure](exposure.md) what a break-in gives an attacker. [afakt-secret(1)](../../../../manual/reference/commands/afakt/afakt-secret.1.md) describes the commands.

## Where it runs

`afakt server` runs as the person's own user, in the login session whose keychain it uses. That's a LaunchAgent on macOS and a user service on Linux. On Windows, it starts with the session. Vendors' tools are child processes of the server. A workload is a virtual machine without any route to the management API.

`afakt secret` never opens the store itself, because the audit log would miss that. From another machine, a person runs the command [over SSH](access.md#reaching-the-server).

## What's settled

Decisions exist only for these points. Treat everything else on these pages as a proposal. The mark (proposed) shows the choices to look at first.

- Secrets have types. Each type has a provider, and that means Go code in the server behind one small interface.
- The types for models have their names, and so do the gateway's LLM providers. An LLM profile pairs one of those with a secret.
- Values go into the system's keychain, behind an interface that other stores fit too.
- A sign-in comes from the [vendor's own tool](providers.md#each-provider). For a server without a browser, a person makes the Claude token elsewhere. A person also gives API keys.
- afakt sends model vendors no requests of its own. Their tools refresh sign-ins, and check API keys with a short run.
- Each grant has an [audit record](../audit/index.md), and a model request points to its grant.
- For a workload's entry, the supervisor gets the value from the server, and the [workload's proxy adds it](../../../rfcs/0019-workload-trust-boundary/credentials.md#who-adds-it). Only model requests and signatures go through the server.
- The first version runs one server, and images with agents in them are private.
- The command group is `afakt secret`, and agents don't get one.

## Names

- **`create TYPE NAME` (proposed),** not `create PROVIDER NAME`. `kubectl create secret` takes a type too.
- **`reveal` (proposed),** not `decrypt`, because the caller has nothing encrypted, unlike with `aws kms decrypt`. `op` has a `--reveal` option.
- **`list`, `view`, `update`, `rotate`, `delete` (proposed),** not `get`, `describe`, or `edit`. `gh` has the first two, and `aws secretsmanager` the others.
- **Secret provider (proposed),** as in Amazon's Go library, where a [`CredentialsProvider`](https://pkg.go.dev/github.com/aws/aws-sdk-go-v2/aws#CredentialsProvider) is the same kind of interface. No command, error code, or route has the word, so only people who read the code meet it. An LLM provider always has its full name. Anthropic, OpenAI, and Google are vendors.
- **Lock (proposed),** not lease. In Vault, a lease is the time for which a credential is valid.

## Later

The first version is complete without these.

- **Providers from outside afakt,** behind the same interface.
- **1Password Connect** as a store, for more than one server. Locks then need an end time.
- **Image tokens for a worker,** over its link to the server. The first agent run has no worker.
- **Apps for the forge.** GitHub doesn't let an account approve its own pull request, so authors and reviewers need one each.
- **Other types,** such as telemetry headers and keys for usage reports.
- **Large values on Windows,** split into parts, so that a Codex sign-in fits there.
- **`reveal` on remote servers and on Windows.** That needs a passkey or Windows Hello.
- **Sign-in to the API.** After that, `afakt secret` works from another machine without SSH, and the web UI can manage secrets.
