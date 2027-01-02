---
type: Architecture
title: Trials of harness telemetry
description: Observed exporter signals, settings, content, and failure behavior for Claude Code, Codex, and Antigravity.
x-afakt-id: 01mb8fgmdkefbs2fy7nw2mv8eq
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
tags: [observability, workloads]
sidebar: {order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trials of harness telemetry

These trials tested native exporters against stand-ins. The original public summary is the evidence for the results below. Raw captures and trial code are unavailable for review here. The trials establish what the harnesses sent in these fixtures. Before enabling a pinned version in afakt, repeat the relevant checks through the shared intake, including the agy content probes and certificate check. [Original trial summary and observations](https://github.com/tbhb-dev/afakt/tree/c38ccc18e0a5717da7d1ef6800b3e413f9088510/docs/src/content/docs/knowledge/rfcs/0033-harness-telemetry) [RFC 0033](../../../rfcs/0033-harness-telemetry/index.md)

## Claude Code and Codex setup

- **Programs:** these were Claude Code 2.1.352 and Codex 0.180.0 for Linux on x86-64, from the addresses and with the digests in the [agents image](https://github.com/tbhb-dev/afakt/tree/e2dd60680b3cd103f11a1639923492085fcc2b5f/images/workload-agents).
- **Commands:** `claude -p` and `codex exec` with the options that an agent's launch uses, without a model, an effort, or a list of commands. Codex had the image's sign-in file of placeholders, and the image's settings with the provider's addresses pointed at loopback. Claude Code had a placeholder as its OAuth token.
- **Provider:** a program on loopback whose first answer is a tool call with a shell command, and whose second is a text.
- **Collector:** a program on loopback that saves each request, with Transport Layer Security (TLS) for `otel.afakt.internal` on port 8443 and a certificate authority of the trial.
- **Network:** a sandbox with loopback only. A proxy refused each attempt to connect to another host.
- **Content:** marked texts stood for the content. The trial put them in the prompt and the command, in a file that the command reads, and in the provider's answer and error.
- **A second round,** on 2027-01-01, ran the same versions, with the digests of the image, in a network namespace with loopback only. Its stand-in provider didn't take WebSockets, so Codex fell back to HTTPS.
- **A third round,** on 2027-01-01, ran the same versions, with the digests of the image, on Linux on x86-64, in a network namespace with loopback only. It had its own stand-in provider and collector, over plain HTTP with JSON bodies. Its made-up sign-in tokens had 105 characters for Claude Code and 196 for Codex. The commands were `claude -p` and `codex exec` without the other options of a launch, and the provider again didn't take WebSockets.

## Signals and sizes

| Harness | Logs | Traces | Metrics | Total export size |
| --- | --- | --- | --- | --- |
| Claude Code 2.1.352 | 15 log events | 6 spans | 4 metric names | About 20 KiB in 3 requests |
| Codex 0.180.0 | 31 log events with debug, info, and warn severities | 846 spans when its trace exporter was on | 76 names, 40 also sent as exponential histograms | About 190 KiB in 6 requests, the largest about 150 KiB |

Claude Code's spans cover the turn, model requests, and the tool. Its logs had no severity in this trial. Codex's trace output includes spans for internal work. Both sent metric deltas at their default settings.

## Content

| Run | Where marked content arrived |
| --- | --- |
| Claude Code, default settings | Nowhere |
| Claude Code, a tool that fails | Nowhere |
| Claude Code, an API error | The provider's error, in which the stand-in had repeated the prompt: in `error` of the `api_error` event and of the request's span, and in that span status's message |
| Claude Code, an error that repeats the whole request, third round | In the same three places, 4,864 characters each: the request's headers with `Authorization` and the whole made-up token, and the prompt |
| Codex, a failed stream that repeats the request, and then an answer, third round | In `error.message` of the `codex.sse_event` for `response.failed`, 1,979 characters: the headers with the whole made-up token, and the prompt. A `response.completed` event of the same run had them again |
| Codex, an HTTP 400 that repeats the request, third round | Nowhere. The event's `error.message` was `http 400` |
| Claude Code, content switches on | Prompt, command, output, and answer, in fields including `prompt_text`, `tool_input`, `full_command`, and the `tool.output` span event |
| Codex, default settings | Command and output, in `arguments` and `output` of `codex.tool_result` |
| Codex, `log_user_prompt` on | Also the prompt, in `prompt` of `codex.user_prompt` |
| agy 1.6.4, native HTTP/JSON export | No marked prompt, command output, or provider error text in the inspected exports |

No mark was in Codex's spans or metrics. A Codex run that ends right after its failed stream sends none of the events about it, as in [the failed runs](#settings-and-failure) below. For that reason, the stand-in then answered.

## Model requests

Claude Code's and Codex's requests to the provider, with telemetry as the settings page has it and with none, compared by header names and by the paths in the body:

| Harness | Difference |
| --- | --- |
| Claude Code with its default trace propagation | None |
| Codex with all three exporters | `traceparent` and `tracestate` headers |
| Codex without the trace exporter | None |
| Claude Code, telemetry on and the variable unset, third round | No trace header to the made-up provider, whose address isn't Anthropic's |
| Claude Code, telemetry off and the variable `1` in the user's settings, third round | No trace header |
| Claude Code, `CLAUDE_CODE_PROPAGATE_TRACEPARENT=1` in the user's settings or the environment, with telemetry on | A `traceparent` header |
| Codex, `trace_exporter = "none"` in `requirements.toml`, with `-c` or a user's config that turns it on, and a forged `TRACEPARENT` | None |

The third round checked for `traceparent` and `tracestate`. Claude Code documents how it propagates trace IDs when the user opts in. [Claude Code trace documentation](https://code.claude.com/docs/en/monitoring-usage#traces-beta)

## Settings and failure

| Tried | Result |
| --- | --- |
| A repository's settings for both harnesses | Ignored |
| Claude Code: other addresses in the user's settings and `--settings` | Stayed at the managed address |
| Codex: `-c` for another log exporter, without pins | Logs went to the other address |
| Codex with the exporters in `requirements.toml`, and the same `-c` | Stayed at the pinned address |
| Codex with the pins and a user's config that turns the exporters off, without `--ignore-user-config` | Stayed at the pinned address |
| Codex with the exporters pinned: `-c otel.log_user_prompt=true` | The prompt arrived |
| Forged `OTEL_RESOURCE_ATTRIBUTES` for Claude Code | `service.name` and `afakt.workload.id` arrived forged |
| A collector that never answers | Claude Code ended after 2.7 instead of 0.7 seconds, Codex after 35 instead of 0.4 |
| A port that refuses | No delay |
| Claude Code: `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE=cumulative` in the user's settings, third round | The metrics were cumulative |
| The same, with `delta` in the managed settings | Deltas |
| Codex: the same variable set to `cumulative` in `~/.codex/.env`, third round | The metrics were cumulative. Without the file, deltas |
| `codex exec` with an API error, first round | Exit 1. Traces arrived, but logs and metrics didn't |
| The same, second round, failing after 6 seconds of retries | The first log events arrived, also without the trace exporter. The failed request's events and the metrics didn't |
| The same, failing after 0.2 seconds, 3 runs with the trace exporter and 3 without | One run sent an export of traces, and the other five didn't send anything |

## agy

On Linux x86-64, agy 1.6.4 ran against a made-up provider in print and Agent Client Protocol (ACP) modes. Both exported native logs and spans over OpenTelemetry Protocol (OTLP) HTTP with JSON and protobuf. TLS worked with a trial certificate. Per-signal endpoints, headers, and resource and service overrides took effect. agy refused gRPC and sent only logs and spans even with a metrics exporter variable set. Setting the endpoint variable alone enabled export. Neither the plain `OTEL_*` variables nor the tested settings JSON keys enabled export. Setting `ANTIGRAVITY_OTEL_ENABLED=false` overrode the configured endpoint. Shell tools inherited the exporter settings. The intake would attribute exports from their child processes to the same workload.

With protobuf, each mode sent about 14 KiB in three requests. The resource's native `service.name` was `antigravity`. Log events included `antigravity.execution.completed`, `antigravity.gen_ai.usage`, `antigravity.step.completed`, and `antigravity.tool.execution`. Both modes logged at info, and both HTTP 400 runs logged at error, with `error.type` as an error category. Spans included `invoke_agent`, `chat`, `execute_tool`, steps, and startup. Chat spans and usage events had token counts for the observed generations. An ACP checkpoint request had no matching native chat span.

With the endpoint alone set and with export off, the captured print and ACP model requests matched in method, route, recorded headers, and JSON field paths. Captures excluded credential headers and decoded the bodies. Headers in the capture lacked `traceparent`, `tracestate`, and `baggage`. Byte equality and behavior with a real provider remain unverified.

Killing agy during workload print mode dropped one export in the failure trial, which ran without the proposed proxy and server.

## Not tried

- The proposed end-to-end path with the guest agent, workload proxy, and server intake.
- The shared proxy's certificate on port 443. Claude Code and Codex used a trial collector on port 8443.
- macOS or Windows workers, or arm64 builds, for any harness.
- A real provider, a real signed-in account, or a real model, for any harness. The made-up provider doesn't stream pieces of text, so nothing tried `log_sse_deltas`.
- An interactive session of Claude Code or Codex, and the `--setting-sources ""` of a launch with a list of commands.
- A long run, subagents, Model Context Protocol (MCP) servers, or a repository with its own plugins.
- A collector in front of Loki, Tempo, or Mimir.
- A real provider's error. Only the stand-in repeated a request.
- `user.email`, because no trial signed in.
- `traceparent` on requests to MCP servers, and in an interactive session.
- The filter, the lists, and the server's check for the token. Their code doesn't exist yet.

The agy exports inspected in this trial lacked the prompt, tool output, and provider error markers. Which fields can record those values or tool arguments remains open.
