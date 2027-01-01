---
type: RFC Page
title: Pieces of the work
description: The pieces that build harness telemetry, in order, each at most 400 added lines of code, with what each one waits for.
x-afakt-id: 01mb8fmt3aedttk9qc6xfzhxsj
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [observability, workloads]
sidebar: {label: Pieces, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Pieces of the work

A new module, `harnesstelemetry`, has the server's part and the proxy's part (proposed). The pieces go into the [new tree](../0018-module-layout/index.md) only. Each one adds at most 400 lines of code, without vendored code, and brings its own test. A piece that would go over becomes two, each with its own test. The types of the OpenTelemetry Protocol (OTLP) for logs, traces, and metrics are already in `vendor/`. Agent Client Protocol (ACP) is one of agy's two run modes.

**The first build on afakt doesn't wait for these pieces.** They have to be there before runs that aren't builds move to production.

| # | Piece and its test | Waits for |
| --- | --- | --- |
| 1 | **Identity.** Count the records, attributes, and nesting of an export of logs or spans on the wire, and refuse over a limit. Then parse it, discard unknown fields, set identity, and replace trace IDs and times. Test: the count refuses empty records before parsing, and a claimed identity doesn't pass | Nothing |
| 2 | **Lists for logs and spans.** [Claims, content, and bodies](identity-and-content.md#three-lists), the known names with their [types](identity-and-content.md#types-of-known-fields), and the resource attributes, with `omit` and `include`. It counts what it removes, and puts the [changed rules](index.md#rules-that-change) into the rules file. Test: recorded exports lose claims, content, and bodies, and keep error text and an unknown field. With `include`, known `file_path` and `user.email` values arrive only as `[present]` | 1 |
| 3 | **New names.** The counter and the bounded lines in the server's log. Test: a new name passes, and the server counts it and logs it once. One instance can't use up the room for the rest | 2 |
| 4 | **Patterns and cut.** Walk every string, key, and byte value, replace by [start, pattern, and header name](identity-and-content.md#secrets), and then cut. Test: the filter removes a made-up key wherever it stands, such as in a map's key or a span status's message. A token across the 1 KiB limit doesn't leave a part behind | 2 |
| 5 | **The instance's secrets.** The model route hands the gateway the instance. The gateway keeps what it put into that instance's requests, and reads the current sign-in from the store. The filter runs its check first. Test: the check finds 12 characters of a made-up token, also in base64. After a restart, before any model request, send an old export with the current token in an error message. The collector gets the error with the token removed by the exact check. If the check fails, the server refuses the export | 4, and [the model route](#the-instance-on-the-model-route) |
| 6 | **Launch of an instance.** The agents module stores which instance a launch is bound to, but nothing on `main` finds a launch by its instance. Add that lookup, offer it to the new module, and have it find ended launches too. Test: the lookup finds an ended launch, and nothing for another instance | Nothing |
| 7 | **Route.** The audience `telemetry` in `platform/spiffe`, and the route on the workload API: the instance from the token and the launch from the lookup. For now, the server only counts what passes. Test: a made-up identity doesn't arrive, and an ended instance's token fails | 5 and 6 |
| 8 | **Intake limits.** The limits on a body and on its time, the places for parsing, the [counts by reason](limits.md#whats-counted), and the warning for a launch without telemetry. Test: the server refuses a body that takes longer than 10 seconds, which frees its place. Empty records don't fill the memory | 7 |
| 9 | **Sender.** The server's queue with its [order of dropping](limits.md#what-goes-first), the send to the collector, and the send at a stop. Test: a slow or absent stand-in collector doesn't delay the route. The server counts a failed batch, and the queue drops each kind in order | 7 |
| 10 | **Token hand-over.** The supervisor gets the token for `telemetry` with the others and passes it to the proxy. Test: a harness's provider gets one, also after a renewal. Another provider doesn't. Without one, the launch runs | 7 |
| 11 | **Proxy.** The name, the queue in memory, the answer at once, the send with the token, and the send at the end. Test: an export arrives, and the harness gets its answer while the server doesn't | 7 and 10 |
| 12 | **Proxy limits and refusals.** The rate and size limits, the [handling of refusals](limits.md#refused-and-lost-exports) with its waits, and the counts. Test: a flood stops at the limits, and after a 429 the waits grow. The part for a block of the network comes with the egress block | 11 |
| 13 | **Settings and content.** The settings in the agents image and agy's launch environment, with metrics off. Test: run each harness against a made-up provider, including agy's print and ACP modes. The collector doesn't get a marked text in a content field, or a part of the made-up token. For agy, run the [content probes](identity-and-content.md#prompts-and-tool-content) and verify proxy certificate trust. Start from an afakt trace. At the defaults, the harness receives neither `TRACEPARENT` nor `TRACESTATE`, and model requests have no trace headers. With the user's Claude Code opt-in, the provider gets Claude Code's trace ID. Compare agy's model requests with its proposed exporter settings on and off. **Data arrives** | 3, 8, 9, and 12 |
| 14 | **Metric points.** The count on the wire, and the lists of names, units, keys, values, and bounds. The server still drops what gets through. Test: another value becomes `other`, and another key or bound doesn't pass | 7 |
| 15 | **Totals.** The running totals, the check for deltas, the limit of series, and the metrics exporters in the image. Test: two runs share a series, and a run over the limit doesn't add one. The server refuses a cumulative point | 13 and 14 |
| 16 | **Real harnesses.** With the programs of piece 13, check identity in logs and spans, and content and identity in metrics | 15 |
| 17 | **The operator's stack.** Without new code, run Claude Code, Codex, agy print, and agy ACP on subscriptions on each of Linux, macOS, and Windows, twelve runs in all. The [queries](#the-query) check each launch's logs and any spans, and the metric series by harness | 16, and workers on other computers |

## The instance on the model route

**The exact check comes first.** Exports get in through piece 7's route and nowhere else, and that route waits for piece 5, which can't work until each model request comes with an authenticated instance. This holds on the server's own computer too.

The workload API of `afakt-server-next` authenticates the instance and passes the workload ID and LLM profile to the gateway today. Complete [step 3 of RFC 0023](../0023-spiffe-identities/changes-and-plan.md#steps) for every proxy, including those on the server's own computer. Move model requests to the workload API with the `llm` token and remove the model route on `link.sock`. In piece 5, the workload API also passes the authenticated instance to the gateway (proposed). Its test sends requests from two successive instances of one workload and checks that the gateway records each value for the instance that sent the request.

## Later work

- **A credential that the proxy adds joins the exact check** before the proxy brokers the first credential that matches no secret pattern, such as with the `http` kind of [RFC 0009](../0009-credential-brokering/index.md). The first kinds are GitHub's, whose tokens a pattern finds, so the first version doesn't wait.
- `include`, once agent profiles have `telemetry_content`, with its own design.
- A linked collector and a store, with their own design.

## The query

Piece 17 looks in the operator's Grafana for the logs and spans of each of the twelve runs, by its launch's ID (proposed). `LAUNCH` stands for that ID. Metrics don't have that ID, and runs share their series. The third query checks for metric series by harness in the test window. The per-launch check uses Loki and Tempo.

| Store | Query | Shows |
| --- | --- | --- |
| Loki | `{service_name=~"claude-code\|codex_exec\|antigravity"} \| afakt_agent_launch_id="LAUNCH"` | Each harness's logs by launch, including the turns, tool calls, and token counts it reported |
| Tempo | `{ resource.service.name =~ "claude-code\|antigravity" && span.afakt.agent_launch.id = "LAUNCH" }` | Claude Code's and agy's spans with their timings |
| Mimir | `count by (__name__, afakt_harness) ({afakt_harness=~"claude\|codex"})`, over the time of the runs | Metric series that Claude Code and Codex launches share |
