---
type: Threat Actor
title: "Another account on the computer (TA4)"
sidebar:
  order: 4
description: "A person or program with a different account on the same computer."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mafc4gsvecsvsj2wm52xxz2b
x-afakt-label: TA4
x-afakt-threat-actor-priority: low
---

# Another account on the computer (TA4)

A person or program with a different account on the same computer.

| Priority |
| --- |
| Low |

## Starts with

A shell on the same computer, without the user's rights.

## Wants

The user's workloads.

## Threats

- Workload controlled from another account ([R5](../threats/control-from-another-account.md))
- Model credential misused ([R9](../threats/model-credential-misuse.md))
- GitHub packages token misused ([R11](../threats/packages-token-misuse.md))
- Telemetry read by others ([R13](../threats/telemetry-read-by-others.md))
- Agent runs started, read, or faked through Temporal ([R14](../threats/agent-runs-through-temporal.md))
- Web UI used by others ([R15](../threats/web-ui-used-by-others.md))
