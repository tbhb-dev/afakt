---
type: Threat
title: "Stop delayed by a guest (R7)"
sidebar:
  order: 7
description: "A guest makes the user wait for a stop."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gsnewd9e0extt1vyrmn
x-afakt-label: R7
x-afakt-threat-severity: low
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: low
x-afakt-layers: [L4]
x-afakt-asi: [T4]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
---

# Stop delayed by a guest (R7)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Possible` | Low | L4 | T4 | [TA1](../actors/hostile-guest-code.md) |

## Attack

A guest keeps its connection open and doesn't answer health checks. The user runs `delete`.

## Controls

A stop doesn't depend on the guest, because the supervisor stops the virtual machine itself. `afakt` ends a supervisor that doesn't answer, and the virtual machine ends with it ([C9](../controls/stop-without-the-guest.md)).

## Residual

`shell` and `run -it` send each key to the guest, including the interrupt key. If the guest stops answering, Ctrl-P and then Ctrl-Q end a `shell`. The guest can still get the Ctrl-P. `run -it` doesn't have such keys, so the user has to close the terminal or delete the workload from another one.
