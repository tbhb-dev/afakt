---
type: RFC Page
title: Pieces of the work
description: The pieces that build harness telemetry, in order, each at most about 400 added lines of code, with what each one waits for.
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

A new module, `harnesstelemetry`, has the server's part and the proxy's part (proposed). The pieces go into the [new tree](../0018-module-layout/index.md) only. Each one is at most about 400 added lines of code, without vendored code, and brings its own test. The types of the OpenTelemetry Protocol (OTLP) for logs, traces, and metrics are already in `vendor/`.

| # | Piece and its test | Waits for |
| --- | --- | --- |
| 1 | **Identity.** Count the records, attributes, and nesting of an export of logs or spans on the wire, and refuse over a limit. Then parse it, discard unknown fields, set identity, and replace trace IDs and times. Test: the count refuses empty records before parsing, and a claimed identity doesn't pass | Nothing |
| 2 | **Lists.** The [list of each harness](identity-and-content.md#accepted-fields), and the filter that drops and counts the rest, also error text. Test: recorded exports keep what's listed and lose content and error text | 1 |
| 3 | **Strings and secrets.** Cut strings, and redact secrets. Test: the filter redacts a fake key of a provider, in a value and in a map's key | 2 |
| 4 | **Launch of an instance.** The agents module stores which instance a launch is bound to, but nothing on `main` finds a launch by its instance. Add that lookup, offer it to the new module, and have it find ended launches too. Test: the lookup finds an ended launch, and nothing for another instance | Nothing |
| 5 | **Route.** The audience `telemetry` in `platform/spiffe`, and the route on the workload API: the instance from the token and the launch from the lookup. It also has the limits on a body, the places for parsing, and the [counts by reason](limits.md#whats-counted). For now, the server only counts what passes the filter. Test: a made-up identity doesn't arrive, and an ended instance's token fails. Empty records don't fill the memory | 3 and 4 |
| 6 | **Sender.** The server's queue with its [order of dropping](limits.md#what-goes-first), and the send to the collector. Test: a slow or absent stand-in collector doesn't delay the route, and the queue drops each kind in order | 5 |
| 7 | **Token hand-over.** The supervisor gets the token for `telemetry` and passes it to the proxy with the one for `llm`. Test: a harness's provider gets one, also after a renewal. Another provider doesn't | 5 |
| 8 | **Proxy.** The name, the limits, the queue, the answer at once, the [handling of refusals](limits.md#refused-and-lost-exports), and the send at the end. Test: a flood stops at the limits | 5 and 7 |
| 9 | **Settings and content.** The files in the agents image, with metrics off. Test: each harness of the image runs against a made-up provider. The collector doesn't get a marked text in logs or spans, and model requests don't have trace headers. **Data arrives** | 6 and 8 |
| 10 | **Metric points.** The count on the wire, and the lists of names, keys, values, and bounds. The server still drops what gets through. Test: another value becomes `other`, and another key or bound doesn't pass | 5 |
| 11 | **Totals.** The running totals, the check for deltas, the limit of series, and the metrics exporters in the image. Test: two runs share a series, and a run over the limit adds none | 9 and 10 |
| 12 | **Real harnesses.** With the programs of piece 9, check identity in logs and spans, and content and identity in metrics | 11 |

**Telemetry from a worker on another computer waits** until model requests leave `link.sock`. Until then, such a worker doesn't run workloads.

Later, each with its own design: `include` once agent profiles have `telemetry_content`, a linked collector and a store, and `agy`.
