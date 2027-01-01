---
type: RFC Page
title: Harness settings
description: What Claude Code and Codex send, the files that set their telemetry in a workload, what happens when a task changes them, and how agy would fit later.
x-afakt-id: 01mb8fgmdkefbs2fy7nhzghh24
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [observability, workloads, agents]
sidebar: {label: Harness settings, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Harness settings

## Signals

A headless run with one tool call, in a [trial](trials.md). Codex's trace exporter stays off in a workload:

| | Claude Code 2.1.352 | Codex 0.180.0 |
| --- | --- | --- |
| Log events | 15: the prompt's length, each model request with tokens, cost, and duration, each tool's decision and result, plugins, and settings | 31: the prompt's length and model requests with their token counts. Also each tool's decision and result, and startup steps |
| Spans | 6, for the turn, its model requests, and the tool | None. With the trace exporter on, 846, most of them from Codex's inner workings |
| Metrics | 4 names: sessions, tokens, cost, and active time. [The documentation](https://code.claude.com/docs/en/monitoring-usage#available-metrics-and-events) adds lines of code, commits, pull requests, and edit decisions | 76 names, and 40 of them again as exponential histograms |
| Bytes | About 20 KiB in 3 requests | About 190 KiB in 6 requests, the largest about 150 KiB |
| Metric values | Deltas since the last export | The same |

Both send their turns, tool calls, timings, and token counts.

## Files

Each file below is part of the [agents image](https://github.com/tbhb-dev/afakt/tree/e2dd60680b3cd103f11a1639923492085fcc2b5f/images/workload-agents), where only root can change it. A workload with another image doesn't send telemetry. Neither does one without a `claude-code` or `codex` LLM profile, because only those get the certificate variables that the harness needs today.

**Claude Code,** in `/etc/claude-code/managed-settings.json`:

```json
{
  "env": {
    "CLAUDE_CODE_ENABLE_TELEMETRY": "1",
    "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "1",
    "CLAUDE_CODE_PROPAGATE_TRACEPARENT": "0",
    "OTEL_LOGS_EXPORTER": "otlp",
    "OTEL_TRACES_EXPORTER": "otlp",
    "OTEL_METRICS_EXPORTER": "otlp",
    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
    "OTEL_EXPORTER_OTLP_ENDPOINT": "https://otel.afakt.internal"
  }
}
```

**Codex,** added to `/etc/codex/config.toml`:

```toml
[otel]
log_user_prompt = false
log_sse_deltas = false
exporter = { otlp-http = { endpoint = "https://otel.afakt.internal/v1/logs", protocol = "binary" } }
trace_exporter = "none"
metrics_exporter = { otlp-http = { endpoint = "https://otel.afakt.internal/v1/metrics", protocol = "binary" } }
```

The exporter lines also go into `/etc/codex/requirements.toml`, which [pins them](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/config/src/config_requirements.rs) against every other setting. The content switches aren't pinned, so that a launch can turn them on later.

**Metrics are on once afakt [takes them in](steps.md).** Until then, `OTEL_METRICS_EXPORTER` and `metrics_exporter` are `"none"` in the same places.

- **`log_sse_deltas = false`** leaves out a log event for each piece of a streamed answer. The source says so, and the trials had no such pieces.
- **By default, Codex's metrics exporter is `statsig`,** which isn't the operator's collector. The exporter line replaces it, and so does `none`.
- **Both harnesses trust the proxy's certificate** through variables that a workload with their profile has today: `NODE_EXTRA_CA_CERTS` and `CODEX_CA_CERTIFICATE`. In a trial, Codex didn't send telemetry without the second.
- **The launcher that starts runs today** (`tbhbdev`, outside this repository, so not checked here) doesn't turn on Claude Code's traces or Codex's log exporter. This RFC turns both on.

**Nothing that a harness sends to the model may change:**

- **Codex's trace exporter is off, and pinned off,** because it [adds `traceparent` and `tracestate`](trials.md#model-requests) to model requests. Codex sends logs and metrics.
- **The managed settings hold back Claude Code's `traceparent`.** It didn't add one to requests to another address than Anthropic's. A user's setting of `CLAUDE_CODE_PROPAGATE_TRACEPARENT=1` [made it do so](trials.md#model-requests), and the managed `0` stops that.

## Changes by a task

Since a task is untrusted, the trials tried what it can do to these settings.

| Change | Claude Code | Codex |
| --- | --- | --- |
| A repository's `.claude/settings.json` or `.codex/config.toml` | Ignored: address and content | Ignored, with a warning |
| The user's settings, `--settings`, or `-c` | The address stays. Content switches take effect | The pinned exporters stay. `log_user_prompt` takes effect |
| A setting that adds trace headers to model requests | The managed `0` holds against the user's settings and the environment | The pin holds against `-c` and the user's config, and Codex warns |
| A forged `OTEL_RESOURCE_ATTRIBUTES` in the user's settings | Arrives as resource and metric attributes. The [server removes it](identity-and-content.md#identity) | Not tried |
| A program that sends to `otel.afakt.internal` itself | Possible. The server treats it like the harness | Same |

With root in its workload, a task can change the files too, and then leave records out or invent them. It can also send its own telemetry to another place that [egress](../../engineering/architecture/workloads/network-egress.md) allows. Sending as another workload stays impossible.

By design, Claude Code [doesn't pass `OTEL_*` variables to the programs that it starts](https://code.claude.com/docs/en/monitoring-usage#administrator-configuration), and in the trial neither harness's tool had one. This keeps a project's own tests from sending to afakt by accident.

## `agy` later

`agy` uses the same name and limits, with a list of its own. If it has an exporter setting of its own, the image sets it for print mode and ACP. Otherwise, afakt records spans from what print mode prints, and from its own Agent Client Protocol (ACP) client in a session.
