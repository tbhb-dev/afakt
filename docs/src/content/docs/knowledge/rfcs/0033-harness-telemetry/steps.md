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
| 1 | **Identity.** Vendor the types of the OpenTelemetry Protocol (OTLP) for logs. Count the records, attributes, and nesting of an export of logs or spans on the wire, and refuse over a limit. Then parse it, discard unknown fields, remove claims, set identity, and replace trace IDs and times | Nothing |
| 2 | **Content.** The rules for both harnesses, cut strings, and redact secrets | 1 |
| 3 | **Server.** The audience `telemetry` in `platform/spiffe`, and the route on the workload API. The instance from the token, the launch from the records, the limit of 4 MiB, the places for parsing, the queue with its [order of dropping](limits.md#what-goes-first), the sender to the collector, and the [counts by reason](limits.md#whats-counted). A made-up identity doesn't arrive, empty records don't fill the memory, and an ended instance's token fails | 2, so that nothing unfiltered ever leaves the server |
| 4 | **Hand-over and proxy.** The supervisor gets the token for `telemetry` and passes it to the proxy with the one for `llm`. The proxy has the name, the limits, the queue, the answer at once, and the send at the end. A flood stops at the limits | 3 |
| 5 | **Settings and content.** The files in the agents image, with a test of the image. Each harness of the image runs against a made-up provider, and the collector must not get a marked text in logs or spans. **Data arrives** | 4. A launch's identity also waits for agent launches in the new tree |
| 6 | **Metrics.** The label lists, the totals, and the limit of series. Until then, the server counts metrics and drops them | 3 |
| 7 | **Real harnesses.** With the programs of piece 5, check identity in logs and spans, and content and identity in metrics | 5 and 6 |

Later, each with its own design: `include` once agent profiles have `telemetry_content`, a linked collector and a store, and `agy`.

## What RFC 0023 has built

This is `main` at [`0c99cc933`](https://github.com/tbhb-dev/afakt/tree/0c99cc933dea6cb6859341caa9c120d79e8be000), and the open pull requests, on 2027-01-01.

| Part of the token link | State |
| --- | --- |
| The workload API, with one audience for each route | On `main`, if the server has an address for it |
| Tokens for `llm`, and the model route that takes them | On `main` |
| The supervisor passes the proxy its token for `llm` | On `main` |
| The proxy sends model requests with that token | Not on `main`, and in no open pull request. The proxy still uses `link.sock` and states the workload's ID. A branch, `agent/build-afakt-models-over-link-r1`, has work on it |
| The supervisor gets the credentials with its own token | Open as [tbhb-dev/afakt#3481](https://github.com/tbhb-dev/afakt/pull/3481) |
| The audience `telemetry` | Nowhere. Piece 3 adds it |

- **Pieces 3 and 4 don't wait for any of this to merge.** What they build on is on `main`. Piece 4 changes the supervisor, as tbhb-dev/afakt#3481 does.
- **Telemetry from a worker on another computer waits** for the model requests and the credentials to leave `link.sock`. Until then, such a worker doesn't run workloads.
