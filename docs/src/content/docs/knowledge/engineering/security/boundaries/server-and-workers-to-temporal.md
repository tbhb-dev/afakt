---
type: Trust Boundary
title: "Server and workers to Temporal (TB12)"
sidebar:
  order: 12
description: "Agent runs that wait for a worker, and their results."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01maxjf8hjf7r807t8h9zt4p88
x-afakt-label: TB12
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/temporal-service.md
  protected-by: []
---

# Server and workers to Temporal (TB12)

From [Z3](../zones/user-account.md) to [Z9](../zones/temporal-service.md). Both `afakt-server` and `afakt-worker` connect to Temporal, which never connects to them.

## What crosses

- **From the server:** the start of an agent run. It has the launch ID, the worker's name, the harness, the LLM profile's name, the digest of the image, and the prompt.
- **To the worker with that name:** the same data. The worker starts a workload for it.
- **Back to the server:** the result. It has the IDs of the launch and the workload, the worker's name, the outcome, the exit code, the reason for a failure, and what the agent printed. The printed text comes from the guest, so it's as untrusted as the guest is.

The model credential doesn't cross.

## What protects it

The connection itself is unprotected ([R14](../threats/agent-runs-through-temporal.md)). It has no encryption and no sign-in, and a worker doesn't check who answers at the address.

Anyone who can connect to the service can use it. With the built-in one, that's every account on the computer, because it listens on a loopback address. If a worker on another computer connects through an SSH forward, every account there gets in too. Without asking the server, they can:

- start an agent on a worker, with their own prompt
- read the prompts and results of all agent runs in the service's history ([AF13](../assets/agent-run-history.md))
- take a run from a worker's queue, and report a made-up result

Use only computers where you trust every account. Never put a secret into a prompt.

A stranger's run has limits, because the worker checks each run again before it starts anything. `TestAgentLaunchValidate` covers that check:

- Only Claude Code runs, in a version of afakt's private image.
- A run can't have a repository or open a private address.
- Each agent gets a virtual machine, and [the credential stays in the server](../controls/credential-in-the-server.md).

**The server's own user doesn't need Temporal.** Any program of that user can start agents through the server's socket, and read a result if it knows the launch ID. No person has to agree. Requests from other accounts or over TCP get a refusal, which `TestLaunchCaller` checks.
