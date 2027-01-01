---
type: RFC Page
title: Trials of harness telemetry
description: How Claude Code and Codex behaved with telemetry against a made-up provider, what the trials didn't cover, and the tests that the pieces bring.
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

## Setup

- **Programs:** these were Claude Code 2.1.352 and Codex 0.180.0 for Linux on x86-64, from the addresses and with the digests in the [agents image](https://github.com/tbhb-dev/afakt/tree/e2dd60680b3cd103f11a1639923492085fcc2b5f/images/workload-agents).
- **Commands:** `claude -p` and `codex exec` with the options that an agent's launch uses, without a model, an effort, or a list of commands. Codex had the image's sign-in file of placeholders, and the image's settings with the provider's addresses pointed at loopback. Claude Code had a placeholder as its OAuth token.
- **Provider:** a program on loopback whose first answer is a tool call with a shell command, and whose second is a text.
- **Collector:** a program on loopback that saves each request, with Transport Layer Security (TLS) for `otel.afakt.internal` on port 8443 and a certificate authority of the trial.
- **Network:** a sandbox with loopback only. A proxy refused each attempt to connect to another host.
- **Content:** marked texts stood for the content. The trial put them in the prompt and the command, in a file that the command reads, and in the provider's answer and error.
- **A second round,** on 2027-01-01, ran the same versions, with the digests of the image, in a network namespace with loopback only. Its stand-in provider didn't take WebSockets, so Codex fell back to HTTPS.

## Content

| Run | Where marked content arrived |
| --- | --- |
| Claude Code, default settings | Nowhere |
| Claude Code, a tool that fails | Nowhere |
| Claude Code, an API error | The provider's error, in which the stand-in had repeated the prompt: in `error` of the `api_error` event and of the request's span, and in that span status's message |
| Claude Code, content switches on | Prompt, command, output, and answer, in [the fields of the content rules](identity-and-content.md#content) |
| Codex, default settings | Command and output, in `arguments` and `output` of `codex.tool_result` |
| Codex, `log_user_prompt` on | Also the prompt, in `prompt` of `codex.user_prompt` |

No mark was in Codex's spans or metrics.

## Model requests

Each harness's requests to the provider, with telemetry as the settings page has it and with none, compared by header names and by the paths in the body:

| Harness | Difference |
| --- | --- |
| Claude Code | None |
| Codex with all three exporters | `traceparent` and `tracestate` headers |
| Codex without the trace exporter | None |
| Claude Code, `CLAUDE_CODE_PROPAGATE_TRACEPARENT=1` in the user's settings or the environment | A `traceparent` header |
| The same, with `0` in the managed settings | None |
| Codex, `trace_exporter = "none"` in `requirements.toml`, with `-c` or a user's config that turns it on, and a forged `TRACEPARENT` | None |

Values of headers and of the body weren't compared. The [settings](harness-settings.md#files) keep Codex's trace exporter off and set Claude Code's variable to `0`.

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
| `codex exec` with an API error, first round | Exit 1. Traces arrived, but logs and metrics didn't |
| The same, second round, failing after 6 seconds of retries | The first log events arrived, also without the trace exporter. The failed request's events and the metrics didn't |
| The same, failing after 0.2 seconds, 3 runs with the trace exporter and 3 without | One run sent an export of traces, and the other five didn't send anything |

## Not tried

- A workload, the guest agent, the proxy, or the server. The path doesn't exist yet.
- Port 443. The trial's collector used port 8443.
- The builds for arm64, and a run on a macOS or Windows worker.
- A real provider, sign-in, or model. The made-up provider doesn't stream pieces of text, so nothing tried `log_sse_deltas`.
- An interactive session of either harness, and the `--setting-sources ""` of a launch with a list of commands.
- A long run, subagents, Model Context Protocol (MCP) servers, or a repository with its own plugins.
- A collector in front of Loki, Tempo, or Mimir.

## Tests that the pieces bring

**A made-up identity doesn't arrive.** A stand-in guest sends logs, spans, and points that claim another workload, launch, agent, and `service.name`, on each level, with another run's trace ID. A stand-in collector gets them through the proxy and the server. No claimed value is in what it got. Each record and span has the identity of the instance. Points don't have a workload's or instance's ID. Their identity is `afakt.harness`, and the `service.name` and `deployment.environment.name` of their resource. A token of an ended or quarantined instance gets a refusal, as one for `llm` does.

**A flood stops at the limits.** One workload sends broken exports and exports of the largest size as fast as it can, while a second one sends one record and a model request, and gets a call on its control stream. The second one's record arrives, its calls work, the first one's harness calls return within a second, the proxy's memory stays under its sandbox's limit, and the server counts the broken and dropped ones. Beside it, a second test checks that empty records don't fill the server's memory. Stand-in proxies of five instances send exports of 4 MiB, 2 at once for each, made of nothing but empty records, attributes, or array elements. Before parsing any of them, the server refuses it, and its memory grows by less than 128 MiB (proposed). Meanwhile, a sixth instance's ordinary export arrives.

**Content doesn't get out of the real programs.** Claude Code and Codex, at the image's versions, run against the made-up provider through the server's filter. Runs with an API error and a failing tool are among them. The collector must not get a marked text, whether the content switches are off or on. The model requests must not have trace headers, also when a user's settings ask for them. The test also shows each name and key that's neither on a [list](identity-and-content.md#accepted-fields) nor among the expected drops. [Piece 9](steps.md) brings this test for logs and spans, because the lists are only as good as the test. It runs before the image takes a new version.
