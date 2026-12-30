---
type: RFC Page
title: Security of the identities
description: The risks of afakt's identities, and what limits the damage.
x-afakt-id: 01mb43qh9zfp7r22arrbjdk2s6
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T19:45:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Security, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Security

The operator trusts [their computers and every account on them](../../engineering/security/assumptions/trusted-computers.md). Everything in a virtual machine is hostile.

## Risks and limits

| Case | What limits it | What stays |
| --- | --- | --- |
| A guest compromises the proxy | The proxy never has the token for the workload API, so it can't renew anything or request a credential | It can use the workload's tokens for the API and the models for up to 5 minutes, and gets new ones while it runs |
| Somebody steals a token | Encrypted connections, short lifetimes, one audience, and the instance's state on each request | It works from another computer until it ends. One for the workload API can renew itself until the instance ends |
| A token goes to the wrong service | Each service has an audience of its own | Nothing known |
| A hostile worker tries to get another worker's workload | The server takes the worker's ID from the certificate, and checks the claim in the same transaction | A worker can do everything with the workloads placed on it |
| Somebody else uses the pasted command first | It works once, for 5 minutes | The stranger's worker is on the list until the operator removes it |
| A program in the guest connects to the host first | The guest never proves anything, and the host trusts nothing that it says | The start fails, and the next one starts anew |

## A plain token or one with a key

The token for the workload API is a bearer token. Whoever has it can use it. It could be bound to a key of the supervisor, and each request would then also need a signature.

**Recommended for the first build: the plain one.** The token is in the memory of a process that doesn't read what a guest sends, and goes only over encrypted connections. A key would protect against somebody who can read that memory, and they could read the key as well.

## Encryption on the virtual socket

Only the own host is at the other end of a machine's virtual socket. The certificate is still useful, because a guest notices if somebody connected the wrong ends. The connection also works the same on every hypervisor.

**It doesn't protect a guest from its own host,** which starts the machine and writes its files.

Nor does the host learn which program in the guest has connected. That's no loss. Root in the guest could read the old key too.
