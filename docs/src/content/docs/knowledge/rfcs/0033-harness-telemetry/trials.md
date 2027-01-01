---
type: RFC Page
title: Trials of harness telemetry
description: How Claude Code, Codex, and agy behaved with telemetry against a made-up provider, what the trials didn't cover, and the tests that the pieces bring.
x-afakt-id: 01mb8fgmdkefbs2fy7nw2mv8eq
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [observability, agents]
sidebar: {label: Trials, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trials of harness telemetry

## Claude Code and Codex setup

- **Programs:** these were Claude Code 2.1.352 and Codex 0.180.0 for Linux on x86-64, from the addresses and with the digests in the [agents image](https://github.com/tbhb-dev/afakt/tree/e2dd60680b3cd103f11a1639923492085fcc2b5f/images/workload-agents).
- **Commands:** `claude -p` and `codex exec` with the options that an agent's launch uses, without a model, an effort, or a list of commands. Codex had the image's sign-in file of placeholders, and the image's settings with the provider's addresses pointed at loopback. Claude Code had a placeholder as its OAuth token.
- **Provider:** a program on loopback whose first answer is a tool call with a shell command, and whose second is a text.
- **Collector:** a program on loopback that saves each request, with Transport Layer Security (TLS) for `otel.afakt.internal` on port 8443 and a certificate authority of the trial.
- **Network:** a sandbox with loopback only. A proxy refused each attempt to connect to another host.
- **Content:** marked texts stood for the content. The trial put them in the prompt and the command, in a file that the command reads, and in the provider's answer and error.
- **A second round,** on 2027-01-01, ran the same versions, with the digests of the image, in a network namespace with loopback only. Its stand-in provider didn't take WebSockets, so Codex fell back to HTTPS.
- **A third round,** on 2027-01-01, ran the same versions, with the digests of the image, on Linux on x86-64, in a network namespace with loopback only. It had its own stand-in provider and collector, over plain HTTP with JSON bodies. Its made-up sign-in tokens had 105 characters for Claude Code and 196 for Codex. The commands were `claude -p` and `codex exec` without the other options of a launch, and the provider again didn't take WebSockets.

## Content

| Run | Where marked content arrived |
| --- | --- |
| Claude Code, default settings | Nowhere |
| Claude Code, a tool that fails | Nowhere |
| Claude Code, an API error | The provider's error, in which the stand-in had repeated the prompt: in `error` of the `api_error` event and of the request's span, and in that span status's message |
| Claude Code, an error that repeats the whole request, third round | In the same three places, 4,864 characters each: the request's headers with `Authorization` and the whole made-up token, and the prompt |
| Codex, a failed stream that repeats the request, and then an answer, third round | In `error.message` of the `codex.sse_event` for `response.failed`, 1,979 characters: the headers with the whole made-up token, and the prompt. A `response.completed` event of the same run had them again |
| Codex, an HTTP 400 that repeats the request, third round | Nowhere. The event's `error.message` was `http 400` |
| Claude Code, content switches on | Prompt, command, output, and answer, in [the fields of the content rules](identity-and-content.md#prompts-and-tool-content) |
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

The third round checked for `traceparent` and `tracestate`. The design for the [trace ID in the header](harness-settings.md#traceparent) follows Claude Code's documentation. The [proposed settings](harness-settings.md#files) keep Codex's trace exporter off and leave Claude Code's variable to the user under [choice 4](index.md#decisions-to-make).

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

On Linux x86-64, agy 1.6.4 ran against a made-up provider in print and Agent Client Protocol (ACP) modes. Both exported native logs and spans over OpenTelemetry Protocol (OTLP) HTTP with JSON and protobuf. TLS worked with a trial certificate. Per-signal endpoints, headers, and resource and service overrides took effect. agy refused gRPC and sent only logs and spans even with a metrics exporter variable set.

With the endpoint alone set and with export off, the captured print and ACP model requests matched in method, route, recorded headers, and JSON field paths. Captures excluded credential headers and decoded the bodies. The recorded headers lacked `traceparent`, `tracestate`, and `baggage`. Byte equality and behavior with a real provider remain unverified.

The failure trial killed agy and recorded one dropped export in workload print mode. The proposed shared proxy and server were outside the trial.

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

## Tests that the pieces bring

**A made-up identity doesn't arrive.** A stand-in guest sends logs, spans, and points that claim another workload, launch, agent, and `service.name`, on each level, links included, with another run's trace ID. A stand-in collector gets them through the proxy and the server. No claimed value is in what it got. Each record and span has the identity of the instance. Points don't have a workload's or instance's ID. Their identity is `afakt.harness`, and the `service.name` and `deployment.environment.name` of their resource. A token of an ended or quarantined instance gets a refusal, as one for `llm` does.

**A flood stops at the limits.** One workload sends broken exports and exports of the largest size as fast as it can, while a second one sends one record and a model request, and gets a call on its control stream. The second one's record arrives, its calls work, the first one's harness calls return within a second, the proxy's memory stays under its sandbox's limit, and the server counts the broken and dropped ones. Beside it, a second test checks that empty records don't fill the server's memory. Stand-in proxies of five instances send exports of 4 MiB, 2 at once for each, made of nothing but empty records, attributes, or array elements. Before parsing any of them, the server refuses it, and its memory grows by less than 128 MiB (proposed). Meanwhile, a sixth instance's ordinary export arrives.

**A slow body ends at its limit.** A stand-in proxy starts an export and doesn't finish its body in time. The server refuses it after 10 seconds and frees its place for parsing.

**A repeated request doesn't leak the token.** For Claude Code and Codex, at the image's versions, the stand-in provider repeats the whole request with its headers in an error, with a made-up token that the server put in. The harness's telemetry goes through the server's filter. The error's text arrives at the collector's stand-in, which doesn't get any part of that token of 12 characters or more. For Codex, the error is a failed stream with an answer after it, so that the events go out.

**The exact check works after a restart.** Store a made-up current sign-in token whose value matches no pattern. After the server restarts and before a new model request, a stand-in proxy sends a queued export from before the restart. Put the token in the middle of the error text without a header name. The collector gets the error with `[redacted]` in place of the token.

**Content doesn't get out of the real programs by name.** Claude Code, Codex, and agy run against the made-up provider through the server's filter, with marked texts for the prompt, the command, the output, and the answer. Runs with an API error and a failing tool are among them. Exercise agy in print and ACP modes and resolve the [open content item](identity-and-content.md#prompts-and-tool-content). Without `include`, the collector must not get a mark anywhere except in error text, which passes. With `include`, a content field arrives only as `[present]` or as a word count. A mark there fails the test. Bodies still don't arrive. Start the workload from an afakt trace. At the defaults, the harness receives neither `TRACEPARENT` nor `TRACESTATE`, and model requests have no trace headers. With a user's `CLAUDE_CODE_PROPAGATE_TRACEPARENT=1`, the provider receives a header with Claude Code's own trace ID. A run with a cumulative preference for Codex's metrics gets its points refused.

**Each run of the real programs lists the new names,** and fails if a marked text is in a field that it doesn't expect to have it, such as one under a new name. It runs before the image takes a new version. [The pieces](steps.md) bring it for logs and spans first, because it's what catches a new content field.
