---
type: RFC Page
title: Identity and content
description: Which fields of a harness's telemetry pass and which the server removes, the filter for secrets, the identity that the server sets, the labels and series, and how omit holds.
x-afakt-id: 01mb8fgmdkefbs2fy7nmdaz60h
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [observability, workloads, security]
sidebar: {label: Identity and content, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Identity and content

## Identity

The server takes the instance from its authenticated telemetry token and looks up the bound launch in its own records, including an ended launch if the instance is still active. At intake, the server strips owner claims from the export, including `afakt.*`, `deployment.*`, `host.*`, and `service.*` except `service.version`. Workload, instance, agent, and launch identifiers go on records and spans. On resources, afakt sets `service.name` and `deployment.environment.name` and derives `afakt.harness` from the profile. Rewriting trace IDs using both the instance and native ID keeps each instance's traces apart. Times more than five minutes outside the instance's life become arrival times.

A guest can invent its own records. Telemetry is evidence of what an instance reported and never triggers recovery.

## What passes

Under this proposal, the intake removes request and response bodies even with `include`. With `omit`, it drops known prompt, reply, tool argument, and tool output fields. Known fields that remain record only what their type permits. For example, a duration keeps its value, a model name uses a closed list, a command becomes a word count, and a path or email records presence.

Every launch uses `omit` until the planned profile field exists. When available, `include` would record known content as presence or command word counts. Keeping its text would require a further change to `observability-018`.

Error text and unknown fields pass in logs and spans after the secret filter and a 1 KiB string cap. Error text can contain headers or account details. It can also include parts of a prompt. A new content field poses the same risk. The server counts unknown names and logs a bounded sample. Fields outside the protobuf schema go away during parsing.

Before enabling agy export, probe prompt, tool arguments, tool output, and provider error text with distinct markers in both modes. Add confirmed prompt and tool fields to the shared content list. Check any error text against the shared rules for errors, bodies, and secrets. The [trial](../../engineering/architecture/observability/harness-telemetry-trials.md#agy) found an error category but leaves the content field inventory open. Probes against pinned versions also check for content under new names before image updates.

## Secrets

The server filters names, keys, strings, bytes, record bodies, and span status messages before truncation. For the authenticated instance, the filter checks credentials injected by the gateway and its current sign-in, including fragments of 12 bytes or more and base64 forms. Other checks cover afakt's token prefixes, known secret patterns, and values following credential header names.

Per instance, the gateway keeps the injected values in memory until the instance ends or the server restarts. Exact matching happens in the gateway without giving the intake the credentials. After a restart, the stored sign-in covers exports that arrive before a model request. If the check fails, the server refuses the export for the proxy to retry. A replaced value can still escape after restart. Other gaps include short or split fragments, other encodings, and secrets from guest files or environment variables that match no pattern. No trial verified the filter.

The intake applies the filter to telemetry. Model answers still pass through the gateway unchanged.

## Labels and series

Metrics and resource attributes take listed names and values. The server drops new metrics. Unlisted values such as model names become `other`. Run identifiers and exemplars stay out. It accepts delta points with listed histogram bounds and drops Codex's duplicate exponential histograms. When runs share labels, the server adds their deltas and emits cumulative totals every ten seconds. A restart resets the totals. Each instance can add 500 series and the server has room for 3,000.

Loki can index resource attributes, and Mimir can attach them to metric series. Closed lists apply to resources on all signals. If the operator enables Tempo's span metrics generator, it can also turn workload span names into labels. Its own series limit bounds that conversion. Inspect logs and spans by launch in Loki and Tempo and metric series by harness in Mimir.
