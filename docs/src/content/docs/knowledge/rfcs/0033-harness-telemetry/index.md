---
type: RFC
title: Harness telemetry
description: Proposes a path for the logs, traces, and metrics of Claude Code and Codex from a workload to the operator's collector, with their identity and the content that afakt removes.
x-afakt-id: 01mb8fgmdkefbs2fy7na8fgv05
x-afakt-label: RFC-0033
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
tags: [observability, workloads, security]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Harness telemetry

## Summary

Claude Code and Codex record their own turns, tool calls, timings, and token counts with OpenTelemetry. The operator already reads that in their stack, but only for runs that don't use afakt. Today, a run on afakt doesn't send it. This RFC changes that.

| Question | Answer (proposed) | Page |
| --- | --- | --- |
| What do the harnesses send? | Logs and metrics, and from Claude Code also traces, as OpenTelemetry Protocol (OTLP) over HTTP, set by files in the agents image | [Harness settings](harness-settings.md) |
| To which address? | `https://otel.afakt.internal`, which the workload proxy answers, like `llm.afakt.internal` | [The path](path.md) |
| What proves who sent it? | A token of RFC 0023 for `telemetry`, which the supervisor gives the proxy. The server takes the identity from it | [The path](path.md#the-token) |
| What does afakt drop? | Whatever isn't on a list for its harness, such as prompts, tool content, error text, and claims of identity. Also whatever is over a limit | [Identity and content](identity-and-content.md) |

The server filters what arrives and passes it to the collector that gets the server's own telemetry, so the first version doesn't add a store. `main` doesn't have a receiver for a workload's OTLP or a setting for a harness's exporter yet.

## Results of the trials

The trials used the versions of Claude Code and Codex in the agents image, with a made-up provider, in two rounds. [Trials](trials.md) says how, and what they didn't cover.

- **Codex puts tool arguments and tool output into its log events,** even with `log_user_prompt = false`.
- **In runs that succeeded, Claude Code's events and spans didn't have content at their defaults.** After an API error, they had the provider's error text, in which the stand-in provider had repeated the prompt.
- **Codex's trace exporter adds `traceparent` and `tracestate` to its model requests.** With its other exporters, and with each one of Claude Code's at their defaults, the header names and the paths in the body didn't change. A user's setting can make Claude Code add `traceparent`, and a managed setting stops it.
- **A repository's settings can't change either harness's telemetry.** User settings and flags can turn content on, so the server has to remove it.
- **A collector that never answers delays the end of a run,** by about 2 seconds for Claude Code and 35 for Codex. For that reason, the proxy answers before it forwards anything.
- **A `codex exec` run that fails loses what Codex hadn't sent.** In the trials, that was always the failed request's events and the metrics.

## Decisions to make

| # | Question | Recommendation (proposed) | Risk or cost of the recommendation |
| --- | --- | --- | --- |
| 1 | Accept only the fields on a [list for each harness](identity-and-content.md#accepted-fields), or pass on more? | Only the list, as [`observability-017`](../../../../../rules/engineering/observability.yaml#observability-017) says. Passing fields beyond it needs a change to that rule, and passing error text a change to [`observability-010`](../../../../../rules/engineering/observability.yaml#observability-010) | The server drops what a new version adds, and what no recording had, until somebody adds it |
| 2 | Keep Codex's trace exporter off? | Yes. It adds two headers to each model request, and nothing that a harness sends to the model may change. Turning it on takes the operator's word | Codex doesn't send spans. A `codex exec` run that fails at once then doesn't send any telemetry |
| 3 | May the server add up the metrics, so that no session or workload is a label? | Yes. [`observability-009`](../../../../../rules/engineering/observability.yaml#observability-009) keeps identifiers out of labels | No metric of one run. The logs and spans have the numbers of each run |
| 4 | Relay in the server now, and a linked collector later? | Yes. The filter is afakt's own code either way | The queue isn't on disk. A server restart loses what's waiting |
| 5 | Turn on Claude Code's traces, which Anthropic calls beta? | Yes. Its spans show each turn with its requests and tools | Their names and attributes can change with a version |
| 6 | Accept that a failed `codex exec` run loses what it hadn't sent? | Yes. afakt can't change that without changing Codex | A failed run is often the one to read. The launch's record and the gateway's still say what happened |

**There's another way for decision 2** (not recommended): turn the exporter on, and have the LLM gateway take `traceparent` and `tracestate` out of Codex's requests. Codex then sends spans, and the model gets what it gets without them. But the gateway would no longer pass on everything except the token, which is the operator's rule too.

## What's settled

- Each harness's own OpenTelemetry setting points at afakt. Setting it doesn't count as altering the harness, because the rule against that covers what a harness sends to the model. The settings add nothing to that, so Codex's trace exporter stays off.
- Telemetry of a harness isn't a choice of the agent. Only its content is: prompts and tool content stay out unless the agent's profile sets `telemetry_content` to `include`. The default is `omit`. No page or code on `main` has that field yet.
- A workload's telemetry is untrusted. It can be false or contain a secret, and there can be far too much of it. A detector doesn't start a recovery from it.
- `agy` comes later.
- The operator's stack is outside afakt, behind an OpenTelemetry endpoint.

## First version and after

**The first version** is [pieces 1 to 9](steps.md). It sends the logs of Claude Code and Codex, and Claude Code's traces, to the operator's collector, filtered, and with their identity. Each export has a token, and piece 9 tests the content rules against the real programs. Metrics follow in pieces 10 and 11, and the other tests with the real programs in piece 12. Later work has its own designs:

- content with `include`
- a linked collector and a store
- `agy`

## Pages

| Page | Covers |
| --- | --- |
| [The path](path.md) | Each hop from the harness to the collector, and the ways that this RFC rejects |
| [Harness settings](harness-settings.md) | What each harness sends, how afakt sets it, what a task can change, and `agy` |
| [Identity and content](identity-and-content.md) | The attributes, the labels and series, the content rules, and secrets |
| [Limits and failure](limits.md) | Sizes, rates, what's dropped first, what's counted, and what's lost |
| [Trials](trials.md) | What the harnesses did, what nobody tried, and the tests to build |
| [Pieces](steps.md) | The order of the work |

## What changes on approval

This RFC doesn't change another page. After approval, the pieces change these:

- [Observability](../../engineering/architecture/observability/index.md#the-path-from-each-source) says that a harness sends to an address on the worker, and that the worker accepts only known fields. It becomes the workload proxy, and the server accepts only the known fields.
- The [building block view](../../engineering/architecture/05-building-block-view.md) moves its telemetry endpoint from the worker to the proxy and the server.
- RFC 0023 gets `telemetry` in its [audiences](../0023-spiffe-identities/tokens-and-routes.md#audiences), the route in its [workload API](../0023-spiffe-identities/tokens-and-routes.md#workload-api), and a body of 4 MiB in its [limits](../0023-spiffe-identities/tokens-and-routes.md#limits), with piece 5.
- The [threat model](../../engineering/security/threat-model/index.md) gets a new path: untrusted records go from a workload to the operator's collector. The [limits](limits.md) and the [filter](identity-and-content.md) are the answer.

The [draft RFC on afakt's own telemetry](https://github.com/tbhb-dev/afakt/pull/3466) leaves the path, the proof of the sender, the exporter settings, Codex's log exporter, and which fields pass to this RFC. This RFC uses its attribute, metric, and reason names, and adds one reason, [`invalid`](limits.md#whats-counted). It leaves the collector, the store, and the production settings of that draft, and its other choices, open.
