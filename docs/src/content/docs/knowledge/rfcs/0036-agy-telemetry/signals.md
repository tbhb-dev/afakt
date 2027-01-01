---
type: RFC Page
title: Operational signals
description: Compares the signals from Antigravity with those from Claude Code and Codex.
x-afakt-id: 01mb9ar7qyfb6ve64yp579zfzt
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T19:12:00Z"
x-afakt-relations: {part-of: [index.md]}
sidebar: {label: Operational signals, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Operational signals

The agy 1.6.4 trial ran print and Agent Client Protocol (ACP) modes on Linux x86-64 with a stand-in provider. For comparison, [RFC 0033][settings] ran Claude Code 2.1.352 and Codex 0.180.0 headless. Codex spans came from a trial with its trace exporter on. RFC 0033 proposes logs and metrics for Codex workloads.

| Operational question | Claude Code | Codex | agy source and remaining gap |
| --- | --- | --- | --- |
| When did the turn run? What were the session and turn counts? | Interaction spans, session count, and active time | Timings for phases and turns. Counts for threads and turns. | Native turn and step spans in both modes. The launcher counts print launches, completed turns and ACP sessions from replies to `session/new`. Process lifetime and ACP prompt round-trip time measure different intervals. |
| Which model ran, and how much did it use? | Request spans and events with model, attempts, timing, tokens, and cache use | Request and stream events with reasoning and cache tokens | Native chat spans describe the harness. The gateway supplies model, attempts, wire timing, HTTP outcome and final tokens, including background calls. Live usage in ACP measures context size. |
| What did it cost or change? | Cost and documented edit and activity counters | Cost was unavailable in the trial | Billed cost, cache charges by lifetime, and structured counts of edits, commits, and pull requests remain unavailable. |
| Which tool ran and did it work? | Tool spans, result, and duration | Tool result, timing, and counts | Native tool and step timing in both modes. The launcher can report a shell exit when print exposes it or ACP supplies a structured exit code. A finished tool step can have a nonzero shell exit. The trial didn't verify a successful Model Context Protocol (MCP) call. |
| Was a tool allowed, and how long did it wait? | Tool decisions and time blocked on the user | Tool decisions and guardian checks | The launcher pairs ACP permission requests and replies to report the decision and time spent waiting. Automatic decisions can lack an exchange. Print reports refusal categories and lacks a complete per-call history. |
| When did a response start? | Events with prompt and response length or optional text | Prompt event and first-token timing | ACP stream observation gives time to the first visible response chunk. Print can report a result length when present. The launcher emits counts and timings without copying text. |
| Was there an error, a cancellation, or a crash? | API and internal errors | Request and tool errors, process exit | Gateway HTTP and stream outcome, native errors where present, launcher results and child wait status, and supervisor workload termination. ACP stream observation adds cancellation. |
| What happened during startup or inside the engine? | Plugin and settings events | Startup, plugin, and subsystem signals | Native startup and engine spans in both modes. Structured plugin and settings inventories and Codex's subsystem diagnostics are outside parity. |

Native export alone gives the first view of turns, engine errors, tools, and startup. Gateway records fill in model attempts, tokens, and wire errors. The launcher adds the remaining stream and process observations. Native agy sent traces and logs in the trial. No native metrics arrived.

## Turn outcomes

After a provider HTTP 400, `agy acp` returned `end_turn` in the trial. A stop reason alone doesn't mean a turn worked. Keep protocol termination, turn outcome, model request outcome, and process exit as separate facts. Use explicit failure, cancellation or a correlated terminal request error when classifying the turn. A recovered retry and a background checkpoint can fail during a successful turn. Correlate only with identifiers that link the records. Without an explicit turn outcome or a reliable link, show the outcome as unknown and surface the gateway error for the launch.

The trial didn't cover macOS or Windows workers, arm64, a real subscription or provider, the shared intake and filter, Grafana, sustained queue pressure, or power loss.

[settings]: https://github.com/tbhb-dev/afakt/blob/ce8ec0f08dde378051510192a4011d1fc952b883/docs/src/content/docs/knowledge/rfcs/0033-harness-telemetry/harness-settings.md
