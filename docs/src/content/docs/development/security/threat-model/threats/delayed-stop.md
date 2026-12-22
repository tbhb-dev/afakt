---
type: Threat
title: "Stop delayed by a guest (R7)"
sidebar:
  order: 7
description: "A guest makes the user wait for a stop."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsnewd9e0extt1vyrmn
x-afakt-label: R7
x-afakt-threat-severity: low
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: low
x-afakt-layers: [L4]
x-afakt-asi: [T4]
x-afakt-relations:
  actors:
    - ../actors/hostile-guest-code.md
---

# Stop delayed by a guest (R7)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Possible` | Low | L4 | T4 | [TA1](../actors/hostile-guest-code.md) |

## Attack

A guest keeps its connection open and doesn't answer health checks. The user runs `delete`.

## Controls

A stop doesn't depend on the guest, because the supervisor stops the virtual machine itself. `afakt` ends a supervisor that doesn't answer, and the virtual machine ends with it ([C9](../../controls/stop-without-the-guest.md)).

## Residual

Before it stops a workload, `delete` waits up to 90 seconds for the guest to pass a health check. It then stops the guest and reports an error, although the workload is gone.

`shell` sends each key to the guest, including the interrupt key. If the guest stops answering, the user has to close the terminal or delete the workload from another one, because `shell` doesn't have a key of its own that ends the session.
