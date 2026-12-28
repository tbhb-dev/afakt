---
type: Threat
title: "Workload controlled from another account (R5)"
sidebar:
  order: 5
description: "Another account on the computer runs commands in a workload or stops it."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gsneb1rq2cmfmjka5dw
x-afakt-label: R5
x-afakt-threat-severity: medium
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: low
x-afakt-layers: [L4, L6]
x-afakt-asi: [T9, T3]
x-afakt-relations:
  carried-out-by:
    - ../actors/another-account.md
---

# Workload controlled from another account (R5)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Medium | `Unlikely` | Low | L4, L6 | T9, T3 | [TA4](../actors/another-account.md) |

## Attack

Another account on the same computer connects to a supervisor's control socket, then runs commands in the guest or stops it.

## Controls

The workload's folder is private to the user, and each connection has to start with the workload's key ([C7](../controls/control-key.md)).

## Residual

Other processes of the user's own account can still control the workload. They already have the user's rights.
