---
type: RFC
title: Harness telemetry
description: Proposes a path for the logs, traces, and metrics of Claude Code, Codex, and agy from a workload to the operator's collector, with their identity, what afakt removes, and what passes.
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

The operator can use the native OpenTelemetry from Claude Code, Codex, and Antigravity (`agy`) to inspect turns, tool calls, timings, and token counts. This RFC proposes sending that telemetry from afakt workloads to the operator's collector.

| Question | Answer (proposed) | Page |
| --- | --- | --- |
| What do the harnesses send? | All three send logs. Claude Code and agy send traces. Claude Code and Codex send metrics. The agents image and the launch configure OpenTelemetry Protocol (OTLP) over HTTP | [Harness settings](harness-settings.md) |
| To which address? | `https://otel.afakt.internal`, which the workload proxy answers, like `llm.afakt.internal` | [The path](path.md) |
| What proves who sent it? | A token of RFC 0023 for `telemetry`, which the supervisor gives the proxy. The server takes the identity from it | [The path](path.md#the-token) |
| What does afakt remove? | From log records and spans: claims of identity, prompts and tool content without `include`, bodies, and secrets that the filter finds. The server records a field that it knows only as its type allows. It passes error text, and any field that it doesn't find on a list. Metrics and resource attributes have closed lists. Whatever is over a limit goes | [Identity and content](identity-and-content.md) |

The server filters what arrives and passes it to the collector that gets the server's own telemetry, so the first version doesn't add a store. `main` doesn't have a receiver for a workload's OTLP or a setting for a harness's exporter yet.

## Results of the trials

The trials ran Claude Code and Codex at the agents image's versions against a made-up provider. A separate trial used agy 1.6.4 in print and Agent Client Protocol (ACP) modes, also with a made-up provider. [Trials](trials.md) describes both.

- **Codex puts tool arguments and tool output into its log events,** even with `log_user_prompt = false`.
- **In runs that succeeded, Claude Code's events and spans didn't have content at their defaults.** After an API error, they had the provider's error text, in which the stand-in provider had repeated the prompt.
- **An error that repeats the request puts the token into telemetry.** It did so in Claude Code and in Codex. The stand-in put the request's headers and its made-up token into an error, and they arrived in the error text.
- **Codex's trace exporter adds `traceparent` and `tracestate` to its model requests.** With its other exporters, and with each one of Claude Code's at their defaults, the header names and the paths in the body didn't change. With a user's `CLAUDE_CODE_PROPAGATE_TRACEPARENT=1`, Claude Code added `traceparent` only when telemetry was on. [The launch keeps afakt's trace context out of the harness's environment](harness-settings.md#traceparent).
- **agy sends native logs and spans in print and ACP modes.** Its endpoint variable enabled OTLP over HTTP, and no metrics arrived.
- **A repository's settings couldn't change Claude Code's or Codex's telemetry in the trials.** User settings and flags can turn content on, so the server has to remove it.
- **A user's preference can turn either one's metrics cumulative.** A managed setting holds Claude Code to deltas, and afakt doesn't have such a setting for Codex.
- **A collector that never answers delays the end of a run,** by about 2 seconds for Claude Code and 35 for Codex. For that reason, the proxy answers before it forwards anything.
- **A `codex exec` run that fails loses what Codex hadn't sent.** In the trials, that was always the failed request's events and the metrics.

## Decisions to make

The operator hasn't ruled on this RFC. Choice 1 is how it reads their answer on which fields pass, and it's here so that they can rule on it knowingly.

| # | Question | Recommendation (proposed) | What it changes, and its cost |
| --- | --- | --- | --- |
| 1 | Do unknown fields and error texts of log records and spans pass? | Yes, after the [filter for secrets](identity-and-content.md#secrets), and a cut at 1 KiB | It changes [two rules](#rules-that-change). Also with `omit`, a part of a prompt, a path, an account's name, or a repeated header can get to the collector, and a new content field passes until somebody sees it. [Codex's source](identity-and-content.md#identity) shows that session log events include `user.email` when the account's data has it. No trial used a signed-in account. That known field records presence. A copy of the address in error text or an unknown field can still pass |
| 2 | Do metric points and resource attributes keep closed lists, with model names as one? | Yes, because they become [labels](identity-and-content.md#labels-and-series). One could read the answer on unknown fields to cover them too | [`observability-008`](../../../../../rules/engineering/observability.yaml#observability-008) stays. Until the code lists it, a new value is `other`, and the server drops a new metric. An unlisted model name also becomes `other` in log records and spans, as the [known field's type](identity-and-content.md#types-of-known-fields) requires |
| 3 | Keep Codex's trace exporter off? | Yes. It adds two headers to each model request. Turning it on takes the operator's word | Codex doesn't send spans. A `codex exec` run that fails at once then doesn't send any telemetry |
| 4 | Leave the user's `CLAUDE_CODE_PROPAGATE_TRACEPARENT` setting alone? | Yes. The user asked Claude Code for the header, and Claude Code sends it itself | With the user's setting at `1`, turning telemetry on makes the model provider receive `traceparent`. This case needs the operator's approval as an exception to the rule for model requests |
| 5 | May the server add up the metrics, so that no session or workload is a label? | Yes. [`observability-009`](../../../../../rules/engineering/observability.yaml#observability-009) keeps identifiers out of labels | No metric of one run. The logs and spans have the numbers of each run |
| 6 | Relay in the server now, and a linked collector later? | Yes. The filter is afakt's own code either way | The queue isn't on disk. A server restart can lose what's waiting |
| 7 | Turn on Claude Code's traces, which Anthropic calls beta? | Yes. Its spans show each turn with its requests and tools | Their names and attributes can change with a version |
| 8 | Accept that a failed `codex exec` run loses what it hadn't sent? | Yes. afakt can't change that without changing Codex | A failed run is often the one to read. The launch's record and the gateway's still say what happened |

**There's another way for choice 1** (not recommended): accept only listed fields for each harness, without error text. It leaves both rules alone. The server drops what a new version adds, until somebody lists it, and a failed run's telemetry doesn't say why it failed.

**There's another way for choice 3** (not recommended): turn the exporter on, and have the LLM gateway take `traceparent` and `tracestate` out of Codex's requests. Codex then sends spans, and the model gets what it gets without them. But the gateway would no longer pass on everything except the token, which is the operator's rule too.

**Another way for choice 4** is for afakt's managed settings to set `CLAUDE_CODE_PROPAGATE_TRACEPARENT=0`. No `traceparent` goes to the model provider, and the user's setting has no effect.

### Rules that change

Choice 1 changes approved rules. The [rules file](../../../../../rules/engineering/observability.yaml) changes in the build, after approval. This is the proposed wording.

**`observability-017`:**

> Treat telemetry from a workload as untrusted. Set its owner, and drop what claims another one. In metrics and resource attributes, accept only known names and values. In log records and spans, drop request and response bodies, and drop prompts and tool content unless the agent's profile includes them. Record a field that the receiver knows only as its type allows, as `observability-018` says. Pass error text and fields that no list of the receiver names after the filter for secrets and the size check. Count the names that aren't known. Limit its size, rate, and number of series, and never start a recovery from it.

The rule's check then reads that the receiver sets each record's owner. It has closed lists for whatever becomes a label. For log records and spans, it lists what it removes, and gives each field that it knows a type. It also counts unknown names, and has a number for the size, the rate, and the series that it accepts. No recovery starts from this data.

**`observability-010`:**

> Keep secrets, credentials, request bodies, and signature headers out of every log record, span attribute, and metric label. In the log records and spans of a workload's telemetry, error text and unknown fields pass after a filter for secrets, although they can repeat a part of a request, and can have a header or a secret that the filter misses.

Its check gets one more part: telemetry of a workload goes through the filter for secrets before it leaves the server.

## What's settled

- Each harness's own OpenTelemetry setting points at afakt. The operator's rule covers what a harness sends to the model. [Choices 3 and 4](#decisions-to-make) cover the settings that can add trace headers to model requests.
- Telemetry of a harness isn't a choice of the agent. Only its content is: prompts and tool content stay out unless the agent's profile sets `telemetry_content` to `include`. The default is `omit`. With `include`, under the [proposed types](identity-and-content.md#omit-include-and-a-hostile-task), only a command's word count and the presence of the rest arrive, without their text. No page or code on `main` has that field yet. The server removes content by the names that it has, so under [choice 1](#decisions-to-make) some content can still get through.
- A workload's telemetry is untrusted. It can be false or contain a secret, and there can be far too much of it. A detector doesn't start a recovery from it.
- The 2027-01-01 decision includes agy's own exporter in this RFC. It points at afakt in both print and ACP modes.
- The operator's stack is outside afakt, behind an OpenTelemetry endpoint.

## First version and after

**Claude Code and Codex telemetry are on the critical path** before runs other than builds move to production. The first version also includes agy's native exporter.

**The first version** is [pieces 1 to 13](steps.md), after [model requests come with their instance](steps.md#the-instance-on-the-model-route). It sends all three harnesses' logs and the traces of Claude Code and agy to the operator's collector after filtering and attribution. Each export has a token, and piece 13 tests the content rules and the filter against the real programs. Claude Code and Codex metrics follow in pieces 14 and 15, the other tests with the real programs in piece 16, and subscription runs on each worker platform, read in the operator's stack, in piece 17. Later work has its own designs:

- content with `include`
- a linked collector and a store

## Pages

| Page | Covers |
| --- | --- |
| [The path](path.md) | Each hop from the harness to the collector, and the ways that this RFC rejects |
| [Harness settings](harness-settings.md) | What each harness sends, how afakt sets it, and what a task can change |
| [Identity and content](identity-and-content.md) | What passes, the three lists, error text, the filter for secrets, the identity, and the labels |
| [Limits and failure](limits.md) | Sizes, rates, what's dropped first, what's counted, the faults, and what's lost |
| [Trials](trials.md) | What the harnesses did, what nobody tried, and the tests to build |
| [Pieces](steps.md) | The order of the work, and the query of the operator's stack |

## What changes on approval

This RFC doesn't change another page. After approval, the pieces change these:

- The [observability rules](../../../../../rules/engineering/observability.yaml) get the [new wording](#rules-that-change), with piece 2.
- [Observability](../../engineering/architecture/observability/index.md#the-path-from-each-source) says that a harness sends to an address on the worker, and that the worker accepts only known fields. It becomes the workload proxy, and the server applies the rule as changed.
- The [building block view](../../engineering/architecture/05-building-block-view.md) moves its telemetry endpoint from the worker to the proxy and the server.
- RFC 0023 gets `telemetry` in its [audiences](../0023-spiffe-identities/tokens-and-routes.md#audiences), the route in its [workload API](../0023-spiffe-identities/tokens-and-routes.md#workload-api), and a body of 4 MiB in its [limits](../0023-spiffe-identities/tokens-and-routes.md#limits), with piece 7. Its [step 3](../0023-spiffe-identities/changes-and-plan.md#steps) comes before piece 5.
- The [threat model](../../engineering/security/threat-model/index.md) gets a new path: untrusted records go from a workload to the operator's collector. Raw exports are in the proxy's memory until the server filters them. The server alone has the collector's credential. The [limits](limits.md) and the [filter](identity-and-content.md#secrets) are the answer.
- The fault catalog gets the [faults](limits.md#faults).

## Where RFC 0029 differs

The [draft RFC on afakt's own telemetry](https://github.com/tbhb-dev/afakt/pull/3466), RFC 0029, leaves the path, the proof of the sender, the exporter settings, Codex's log exporter, and which fields pass to this RFC. This RFC uses its attribute, metric, and reason names. It leaves the collector, the store, and the production settings of that draft, and its other choices, open. The table compares that draft at [`d9fa65ca`](https://github.com/tbhb-dev/afakt/commit/d9fa65caba79bd1e3718f05861ad7a1ab682630e), with rejection reasons checked at [`89fc53db`](https://github.com/tbhb-dev/afakt/commit/89fc53db3bec9f1a5c27a69a0f1ceecc85f829d4).

| Topic | RFC 0029 | This RFC |
| --- | --- | --- |
| What its intake passes | It drops what it doesn't accept | Log records and spans pass whatever no list names |
| Error text | It never records raw error messages of third parties | A harness's error text passes |
| Prompts and tool output with `omit` | They stay out | The server removes the known names. Error text and new fields can still have them |
| Secrets and headers such as `Authorization` | They never appear | The filter removes what it finds |
| Model names in metric labels | Capped at 16, with an exception to `observability-008`, for afakt's own counters | A closed list, for the harnesses' metrics |
| Claims of identity that go | `afakt.` keys and `service.name` | Also `deployment.` and `host.` keys, and other `service.` keys |
| Reasons of a rejection | Six, including `invalid` | Also `content_omitted` |
| Counters | `rejected` and `dropped` | Also `unlisted` and `redacted` |
| Over a limit | It drops excess records | The server refuses the whole export |
| Rate | Records a second | Bytes and requests a second, at the proxy |
| The proxy's counts | The proxy sends its telemetry as records of its own over the server connection | The counts go with the next export |
