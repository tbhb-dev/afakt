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
| Metric values | Deltas since the last export, by default | The same |

Both send their turns, tool calls, timings, and token counts.

## Files

Each file below is part of the [agents image](https://github.com/tbhb-dev/afakt/tree/e2dd60680b3cd103f11a1639923492085fcc2b5f/images/workload-agents), where only root can change it. A workload with another image doesn't send telemetry. Neither does one without a `claude-code` or `codex` LLM profile, because only those get the certificate variables that the harness needs today.

**Claude Code,** in `/etc/claude-code/managed-settings.json`:

```json
{
  "env": {
    "CLAUDE_CODE_ENABLE_TELEMETRY": "1",
    "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "1",
    "OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE": "delta",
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

- **Each harness sends metrics as deltas by default,** and the server [takes no other points](identity-and-content.md#labels-and-series). A user can change the default with `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE`. For Claude Code, the managed `delta` holds against that. Codex [reads the variable](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/otel/src/metrics/client.rs#L726-L737) from its environment, and also from [`~/.codex/.env`](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/arg0/src/lib.rs#L314-L326), so afakt can't pin it. A [trial](trials.md#settings-and-failure) showed both. The server refuses the points of such a run and counts them.
- **`log_sse_deltas = false`** leaves out a log event for each piece of a streamed answer. The source says so, and the trials had no such pieces.
- **By default, Codex's metrics exporter is `statsig`,** which isn't the operator's collector. The exporter line replaces it, and so does `none`.
- **Both harnesses trust the proxy's certificate** through variables that a workload with their profile has today: `NODE_EXTRA_CA_CERTS` and `CODEX_CA_CERTIFICATE`. In a trial, Codex didn't send telemetry without the second.
- **The launcher that starts runs today** (`tbhbdev`, outside this repository, so not checked here) doesn't turn on Claude Code's traces or Codex's log exporter. This RFC turns both on.

**The proposal pins Codex's trace exporter off,** because it [adds `traceparent` and `tracestate`](trials.md#model-requests) to model requests. Codex sends logs and metrics.

## `traceparent`

**[Choice 4](index.md#decisions-to-make) proposes leaving `CLAUDE_CODE_PROPAGATE_TRACEPARENT` to the user.** Without it, Claude Code [doesn't add `traceparent`](https://code.claude.com/docs/en/monitoring-usage#traces-beta) to model requests for a base URL that isn't Anthropic's, and in a workload that URL is `llm.afakt.internal`. By default, then, no `traceparent` goes to the provider.

**With the user's setting at `1`, turning telemetry on changes what the model provider receives.** Claude Code adds the header to its model requests, and the gateway passes it on like the harness's other headers. By Claude Code's documentation, the header then also goes to Model Context Protocol (MCP) servers that it reaches over HTTP, and the commands that it starts get `TRACEPARENT`. The [trials](trials.md#model-requests) found the header only with telemetry on. The [documented trace behavior](https://code.claude.com/docs/en/monitoring-usage#traces-beta) gives these trace IDs in a headless or Agent SDK run:

| `TRACEPARENT` in the harness's environment | Trace ID in the header |
| --- | --- |
| Unset | The one of Claude Code's own spans |
| Set | The one in the variable, which Claude Code continues |

**For that reason, afakt keeps its trace context out of the harness's environment.** [`observability-015`](../../../../../rules/engineering/observability.yaml#observability-015) says that afakt's trace never goes to a service that afakt doesn't run.

- **afakt sets neither `TRACEPARENT` nor `TRACESTATE` for a harness,**. The [`traceparent` of a call to the guest](../../engineering/architecture/workloads/vm-control-api.md) stays with the call, and never becomes a variable of a command (proposed).
- **The proxy's own `traceparent` doesn't reach the provider.** It's on the [outer request](../../engineering/architecture/workloads/network-credentials.md) to the server, and the gateway sends the harness's inner request.
- **The ID that Claude Code makes isn't afakt's** (proposed reading of the rule). The server gets the spans of that trace, and passes its ID on only [as a hash](identity-and-content.md#identity).

A `TRACEPARENT` that the user sets themselves is theirs, and Claude Code continues it. [Piece 13](steps.md) tests that afakt sets neither variable.

## Changes by a task

Since a task is untrusted, the trials tried what it can do to these settings.

| Change | Claude Code | Codex |
| --- | --- | --- |
| A repository's `.claude/settings.json` or `.codex/config.toml` | Ignored: address and content | Ignored, with a warning |
| The user's settings, `--settings`, or `-c` | The address stays. Content switches take effect | The pinned exporters stay. `log_user_prompt` takes effect |
| A setting that adds trace headers to model requests | Claude Code [adds `traceparent`](#traceparent), and afakt doesn't stop it | The pin holds against `-c` and the user's config, and Codex warns |
| A forged `OTEL_RESOURCE_ATTRIBUTES` in the user's settings | Arrives as resource and metric attributes. The server removes the [claims](identity-and-content.md#claims-of-identity-or-owner) and resource attributes that aren't listed. Another key that Claude Code [copies to its events](https://code.claude.com/docs/en/monitoring-usage#standard-attributes) passes on records | Not tried |
| `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE=cumulative` | The managed `delta` holds | It takes effect, and the server refuses the run's points |
| A program that sends to `otel.afakt.internal` itself | Possible. The server treats it like the harness | Same |

With root in its workload, a task can change the files too, and then leave records out or invent them. It can also send its own telemetry to another place that [egress](../../engineering/architecture/workloads/network-egress.md) allows. Sending as another workload stays impossible.

By design, Claude Code [doesn't pass `OTEL_*` variables to the programs that it starts](https://code.claude.com/docs/en/monitoring-usage#administrator-configuration), and in the trial neither harness's tool had one. This keeps a project's own tests from sending to afakt by accident.

## `agy` later

`agy` uses the same name, limits, and lists, with its own recordings of names and its own lists for metrics. If it has an exporter setting of its own, the image sets it for print mode and ACP. Otherwise, afakt records spans from what print mode prints, and from its own Agent Client Protocol (ACP) client in a session.
