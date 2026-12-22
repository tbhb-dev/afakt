---
type: Threat
title: "Mac exhausted by workloads (R6)"
sidebar:
  order: 6
description: "Workloads use up the processors, memory or disk space of the Mac."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsnexyrw3m91cddywp7
x-afakt-label: R6
x-afakt-threat-severity: low
x-afakt-threat-likelihood: likely
x-afakt-threat-risk: medium
x-afakt-layers: [L4]
x-afakt-asi: [T4]
x-afakt-relations:
  actors:
    - ../actors/hostile-guest-code.md
    - ../actors/runaway-program.md
---

# Mac exhausted by workloads (R6)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Likely` | Medium | L4 | T4 | [TA1](../actors/hostile-guest-code.md), [TA3](../actors/runaway-program.md) |

## Attack

A program in a guest runs all its processors and fills its memory and disks. Or the user forgets workloads, and each one goes on running.

## Controls

Each virtual machine has a fixed size ([C11](../../controls/fixed-machine-size.md)).

## Residual

afakt doesn't limit the number of workloads or how long they run. A workload runs until the user deletes it or the Mac shuts down. No command lists the workloads that are running. The image cache grows with each new image, because afakt doesn't delete old ones.

A hostile image can also make the supervisor's memory grow while it boots. The supervisor collects a list of open ports until the guest stops adding to it, and the list has no size limit. `afakt` stops the boot after 90 seconds.
