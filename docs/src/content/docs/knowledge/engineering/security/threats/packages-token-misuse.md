---
type: Threat
title: "GitHub packages token misused (R11)"
sidebar:
  order: 11
description: "Someone gets the GitHub packages token and reads private packages with it."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01maq2x1j8exhajbmeada0106s
x-afakt-label: R11
x-afakt-threat-severity: medium
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: low
x-afakt-layers: [L4, L6]
x-afakt-asi: [T3]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
    - ../actors/another-account.md
---

# GitHub packages token misused (R11)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Medium | `Unlikely` | Low | L4, L6 | T3 | [TA1](../actors/hostile-guest-code.md), [TA4](../actors/another-account.md) |

## Attack

This needs a saved packages token, which the server can have only on a Mac. Hostile code from a workload takes over a process on the computer and reads the token from the server's memory. Another account on the computer tries to use it through the server.

With the token, they can download each private package that `tbhb-agent` can read. They can't change one.

## Controls

The server sends the token only to GitHub, and answers only the user's own programs ([C16](../controls/packages-token-stays-with-github.md)). A workload can't start a download.

## Residual

The server runs without a sandbox. Whoever takes it over gets the token ([R1](host-process-takeover.md)). Until the token's end date or its deletion at GitHub, they can use it from anywhere.
