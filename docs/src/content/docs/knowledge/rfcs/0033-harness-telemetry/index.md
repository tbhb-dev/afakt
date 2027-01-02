---
type: RFC
title: Harness telemetry
description: Proposes a path for the logs, traces, and metrics of Claude Code, Codex, and agy from a workload to the operator's collector, with their identity, what afakt removes, and what passes.
x-afakt-id: 01mb8fgmdkefbs2fy7na8fgv05
x-afakt-label: RFC-0033
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
x-afakt-relations: {depends-on: [../0023-spiffe-identities/index.md]}
tags: [observability, workloads, security]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Harness telemetry

## Problem

The operator needs native harness telemetry in Grafana to inspect turns, tools, timings, and token counts from afakt workloads. Claude Code and Codex telemetry must reach the operator's collector before production agent runs other than builds move to afakt.

## Proposal

Send each harness's native OpenTelemetry Protocol (OTLP) exports through the workload proxy and afakt server to the operator's collector for Loki, Tempo, and Mimir. Claude Code sends logs, beta traces, and metrics. Codex sends logs and metrics. Antigravity (`agy`) sends logs and traces in print and Agent Client Protocol (ACP) modes.

The proxy accepts exports at `https://otel.afakt.internal` and forwards them to `POST /v1/telemetry/{signal}` with a token for the workload instance. From its own records, the server finds the launch. It filters records before relaying them from a bounded memory queue. Logs and spans include the launch ID. Metrics combine runs by harness and other bounded labels.

This changes the [threat model](../../engineering/security/threat-model/index.md) by adding an intake route for hostile data. Raw exports can contain credentials while queued in the proxy. The gateway also holds injected credentials in memory by instance until it ends or the server restarts, so the server can filter credentials even after rotation. Only the server stores the collector credential. Under the proposed [path and limits](path.md), exports use separate queues from control and model requests. A stopped harness can lose unsent data. The proxy has five seconds to drain exports it already accepted.

Approved [RFC 0029](../0029-telemetry-design/design-rules.md#what-passes-from-a-harness) already calls for filtered unknown fields and error text, and names the planned `telemetry_content` profile setting. The first build uses `omit`. The [content rules](identity-and-content.md) remove known prompts and tool content, but text under a new name or in an error can still pass.

[Trials](../../engineering/architecture/observability/harness-telemetry-trials.md) used Linux x86-64 and stand-in providers. Codex exported tool arguments and output with prompt logging off. Both Claude Code and Codex repeated synthetic credentials in error telemetry. agy exported logs and spans in both modes. A silent collector delayed exit by about two seconds for Claude Code and 35 seconds for Codex. No trial exercised the proposed intake, filtering, proxy certificate, or collector path end to end, a real provider or subscription, macOS or Windows workers, arm64, or queries against the operator's stack. The trial page lists the remaining gaps.

**Rollout.** Complete the authenticated instance path for model requests under [RFC 0023](../0023-spiffe-identities/changes-and-plan.md#steps) on every worker, including the server's own machine, before accepting telemetry. Enable logs and spans first, then metrics once the server accepts them. agy's ACP probes wait for workload ACP launches, which `main` lacks. Verify agy's content fields and proxy certificate trust before enabling its exporter in each mode. agy work must never delay Claude Code or Codex. Before production rollout, verify subscription runs on Linux, macOS, and Windows in the operator's stack.

## Decisions to make

The operator can decide each choice below.

| # | Question | Recommendation | Strongest reason against |
| --- | --- | --- | --- |
| 1 | Pass unknown fields and error text? | Yes. Filter secrets and cap strings at 1 KiB in logs and spans. | Even with `omit`, a prompt, path, email, header, or missed secret can pass. Codex source shows `user.email`. The known field records presence, and a copy elsewhere can still pass. |
| 2 | Close the lists for metrics and resource attributes? | Yes, including model names. | New values become `other` and new metrics disappear until afakt lists them. |
| 3 | Keep Codex traces off? | Yes. Its exporter adds `traceparent` and `tracestate` to model requests. | Codex loses spans, and a fast failure can prevent any export. |
| 4 | Honor Claude Code's user setting for trace propagation? | Yes, leave `CLAUDE_CODE_PROPAGATE_TRACEPARENT` to the user. | With the setting at `1`, enabling telemetry lets Claude Code send `traceparent` to the model provider. |
| 5 | Add metric points across runs? | Yes, to keep run identifiers out of labels. | The operator needs logs or spans to see one run's numbers. |
| 6 | Relay on the server first? | Yes. The relay needs less memory and avoids a dependency conflict with the embedded Temporal. A linked collector can replace the sender later. | A server restart can lose the queue. |
| 7 | Enable Claude Code's beta traces? | Yes, to see turns with their requests and tools. | Names and attributes can change between versions. |
| 8 | Accept unsent telemetry loss when `codex exec` fails? | Yes. The launch and gateway records remain. | The failed request can be the one the operator needs most. |

Choice 1 changes two approved rules. Today `observability-017` accepts only known fields from workloads. Under choice 1, and error text can pass in harness logs and spans. The server sets identity and accepts only listed labels. `observability-010` bars secrets, credentials, request bodies, and signature headers. After filtering, error text and unknown fields can pass even though the filter can miss fragments, headers, or secrets. Dropping those fields and error text would lose diagnostic detail.

Choice 4 makes an exception to the rule that afakt's settings leave model requests as the harness would send them. Telemetry enables Claude Code to act on the user's opt-in. That header goes through the gateway. Forcing the setting to `0` would keep the header out and override the user. Enabling Codex traces and stripping their headers would also change the gateway's pass-through behavior.
