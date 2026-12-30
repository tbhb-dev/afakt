---
type: Trust Boundary
title: "Server and workers to Temporal (TB12)"
sidebar:
  order: 12
description: "Agent runs that wait for a worker, and their results."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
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

## Attack surface

| Entry point | Data |
| --- | --- |
| Start of an agent run, from the server | The launch ID, the worker's name, the harness, the LLM profile's name, the digest of the image, and the prompt |
| Task for the worker with that name | The same data. The worker starts a workload for it |
| Result, back to the server | The IDs of the launch and the workload, the worker's name, the outcome, the exit code, the reason for a failure, and what the agent printed. The printed text comes from the guest, so it's as untrusted as the guest is |

The model credential doesn't go to Temporal.

## What protects it

Nothing. The connection has no encryption and no sign-in, and a worker doesn't check who answers at the address. The user has to trust everybody who can connect to the service ([A1](../assumptions/trusted-computers.md)), because these people can start agents and report made-up results. They can also read the service's history ([AF13](../assets/agent-run-history.md)).

- **The built-in service** listens on a loopback address, so every account on the computer can connect.
- **With an SSH forward** for a worker on another computer, every account there can connect too.
- **For a service at another address,** its operator decides who can connect. Don't use one over a network that others share, because they could read and change the data.

Never put a secret into a prompt.
