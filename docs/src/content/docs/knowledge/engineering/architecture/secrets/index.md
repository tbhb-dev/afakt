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

afakt needs credentials for model vendors, forges, and other services. These pages describe how it creates, keeps, uses, and replaces them. They show the finished design, and nobody has built it yet.

## The whole in five minutes

![A person runs afakt secret or uses the web UI, which calls the secrets service in afakt server through the API. To get a new value, the service starts a provider binary, one for each type. For a sign-in, the provider runs the vendor's tool. afakt keeps values in the secret store, such as the system's keychain, and records in the database. One version at a time goes to the LLM gateway or to other parts, such as forge and telemetry. A worker, or afakt with the option for local workloads, gets a short-lived token to pull an image, and no value. A workload with an agent sends a model request to the gateway, which sends the same request with the credential to the model vendor.](./overview.d2)

- **A secret has a type and a name.** `codex-login` is a type, and `codex-primary` is a name that a person chose. The [type](types.md) says how afakt checks, refreshes, and uses the value.
- **A provider creates it.** `afakt secret create codex-login codex-primary` makes the server start a small program for that type, the [provider](providers.md). It runs the vendor's own sign-in or asks for a key.
- **The value goes into a store.** On a person's computer that's the system's keychain. A server can use encrypted files or 1Password Connect. The rest of the server uses one [interface](stores.md) for all, and settings refer to a secret as `secret:codex-primary`.
- **The database has the rest,** such as the name, the type, the state, and the number of the current version. It never has a value.
- **Parts of the server use it.** For each launch, the LLM gateway gets a [grant](access.md#grants), and afakt records it first. It adds the credential to a request that has already left the workload. An agent never sees a secret.
- **One type makes short-lived tokens.** The key of a GitHub App never leaves the server. A worker that pulls a private image gets a [token](access.md#tokens-from-a-github-app) from it, which ends within an hour.
- **Some secrets change in use.** One server at a time [refreshes](rotation.md) a Codex or `agy` sign-in, and writes a new version before anyone uses it.
- **A person can look, with proof.** `afakt secret decrypt` is the only command that shows a value. It [requires](access.md#decrypt) a fingerprint, a password, or a passkey each time.

Everything that touches a value runs on the server's machine. The command can run elsewhere, and then only shows links and passes on answers.

## Pages

| Page | Covers |
| --- | --- |
| [Types](types.md) | The record of a secret, names and references, states, and the types |
| [Providers](providers.md) | The program that creates a secret, and its messages with the server |
| [Store](stores.md) | The interface, an adapter for each system, and disagreement with the database |
| [Rotation](rotation.md) | Versions, refreshes, crashes, expiry, and deletion |
| [Access](access.md) | Permissions, grants, tokens from a GitHub App, audit entries, gateway profiles, the API, and decrypt |
| [Deployment](deployment.md) | Which part runs on which machine |
| [Failures](failures.md) | Each error, and what a person and an agent see |
| [Exposure](exposure.md) | What a break-in gives an attacker, and what afakt can't prevent |

Some points don't wait for a decision anymore. Secrets have types, and each type has a provider binary. The gateway has profiles. Values go into the system's keychain, behind an interface, and the commands have their names. A choice with the mark (proposed) still waits for a decision, and so does everything that follows from it. Each page ends with its open questions.

## Commands

[afakt-secret(1)](../../../../reference/commands/afakt/afakt-secret.1.md) describes the commands `create`, `list`, `view`, `update`, `rotate`, `decrypt`, and `delete`. They belong to `afakt`, the command for people. `af`, the command for agents, has none of them.

## Related pages

- [Network credentials](../workloads/network-credentials.md) covers how a workload uses a service without holding its secret.
- [Workload storage](../../../rfcs/0001-workload-storage/index.md) describes where files of a workload go. A secret never goes there.
- [The threat model](../../security/threat-model/index.md) describes the attackers.
