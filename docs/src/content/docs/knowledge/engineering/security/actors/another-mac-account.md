---
type: Threat Actor
title: "Another account on the Mac (TA4)"
sidebar:
  order: 4
description: "A person or program with a different account on the same Mac."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gsvecsvsj2wm52xxz2b
x-afakt-label: TA4
x-afakt-threat-actor-priority: low
---

# Another account on the Mac (TA4)

A person or program with a different account on the same Mac.

| Priority |
| --- |
| Low |

## Starts with

A shell on the same Mac, without the user's rights.

## Wants

The user's workloads.

## Threats

- Workload controlled from another account ([R5](../threats/control-from-another-account.md))
- Model credential misused ([R9](../threats/model-credential-misuse.md))
- GitHub packages token misused ([R11](../threats/packages-token-misuse.md))
- Telemetry read by others ([R13](../threats/telemetry-read-by-others.md))
