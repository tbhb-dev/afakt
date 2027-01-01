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

A new module, `harnesstelemetry`, has the server's part and the proxy's part (proposed). The pieces go into the [new tree](../0018-module-layout/index.md) only. Each one is at most about 400 added lines of code, without vendored code, and brings its own tests.

| # | Piece | Waits for |
| --- | --- | --- |
| 1 | **Identity.** Vendor the types of the OpenTelemetry Protocol (OTLP) for logs. Parse an export of logs or spans, discard unknown fields, remove claims, set identity, and replace trace IDs and times | Nothing |
| 2 | **Content.** The rules for both harnesses, cut strings, and redact secrets | 1 |
| 3 | **Server.** The route, the instance and launch from the records, the queue, the sender to the collector, and the counts. A made-up identity doesn't arrive | 2, so that nothing unfiltered ever leaves the server |
| 4 | **Proxy.** The name, the limits, the queue, the answer at once, and the send at the end. A flood stops at the limits | 3 |
| 5 | **Settings.** The files in the agents image, with a test of the image. **Data arrives** | 4. A launch's identity also waits for agent launches in the new tree |
| 6 | **Metrics.** The label lists, the totals, and the limit of series. Until then, the server counts metrics and drops them | 3 |
| 7 | **Real harnesses.** Run each harness of the image against a made-up provider, and check content and identity | 5 and 6 |

Later, each with its own design: `include` once agent profiles have `telemetry_content`, a token for the audience `telemetry` with [RFC 0023's tokens](../0023-spiffe-identities/changes-and-plan.md#steps), a linked collector and a store, and `agy`.
