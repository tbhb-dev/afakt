---
type: RFC
title: Antigravity telemetry
description: Proposes telemetry for Antigravity print mode and sessions in afakt workloads.
x-afakt-id: 01mb9ar7qdfcjtn8q5hsk1xg9a
x-afakt-label: RFC-0036
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T19:12:00Z"
tags: [observability, workloads, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Antigravity telemetry

## Summary

The operator should be able to read the same operational signals for `agy -p` and `agy acp` in their stack as for Claude Code and Codex. Start with native Antigravity OpenTelemetry (OTel) logs and spans. Add gateway accounting for model use, then a launcher for outcomes that only the streams or the parent process can see.

This draft depends on the shared intake proposed in [RFC 0033][intake]. It runs beside the critical path and gates neither the first build nor the rollout of Claude Code and Codex telemetry.

## Decisions to make

| Question | Recommendation (proposed) |
| --- | --- |
| What comes first? | Send native traces and logs in both modes once the shared intake and the request comparison pass. Add model accounting and the launcher in separate pieces. [Operational signals](signals.md) |
| Where should the launcher run? | Start the vendor binary from a launcher inside the guest and have the supervisor record how the workload ends. [Workload path](path.md#the-launcher) |
| Who keeps pending exports? | Use the workload proxy's bounded queue and the server relay. Add replay protection for proxy retries. Revisit durable storage with RFC 0033 if measured loss warrants it. [Delivery](path.md#delivery) |
| What counts toward model use? | Count each upstream attempt once in the gateway. Use final provider usage and label checkpoints separately. Show agent calls by default in Grafana. Offer checkpoints and calls of unknown purpose. [Model accounting](model-use.md) |
| What means a turn worked? | Use the Agent Client Protocol (ACP) stop reason to show how the exchange ended. Show an explicit outcome when available. If the client can't link provider errors to a turn, show them with the launch. [Operational signals](signals.md#turn-outcomes) |

[Pieces and verification](steps.md) gives the order, dependencies, and tests for the proposed build.

[intake]: https://github.com/tbhb-dev/afakt/blob/ce8ec0f08dde378051510192a4011d1fc952b883/docs/src/content/docs/knowledge/rfcs/0033-harness-telemetry/index.md
