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

## What passes

**In log records and spans, the server records a field that it knows only as its [type](#types-of-known-fields) allows. Error text and fields that no list names keep their values, subject to the filter and size limit** (proposed). Metrics and resource attributes become labels. For them, only what's on a list gets through. The harness's settings don't change either rule.

| Part of an export | What passes |
| --- | --- |
| Log records and spans, with their names, events, links, statuses, and scopes | Known fields by their [type](#types-of-known-fields), and unknown fields and error text as they're sent. Nothing that the [three lists](#three-lists) remove |
| Resource attributes, on every signal | `service.version` and `os.type`, each with [listed values](#labels-and-series), beside the [identity](#identity) that the server sets |
| Metric names, units, scope names, and points | What the [lists for metrics](#labels-and-series) have |
| Metric descriptions, exemplars, and fields that the server's protobuf types don't know | Nothing. The [filter](#secrets) can't read an unknown field, and an exemplar has open attributes and a trace ID |

Whatever passes then goes through the [filter for secrets](#secrets), and the server cuts each string at 1 KiB.

## Three lists

The code has three lists of names for what it removes from log records and spans. A name counts wherever it's the key of an attribute or of a map, at any depth.

### Claims of identity or owner

Keys that start with `afakt.`, `deployment.`, `host.`, or `service.`, except `service.version`, which stays as the harness's claim. The server removes them on every level, and [sets its own](#identity).

### Prompts and tool content

Without `telemetry_content: include`, the server removes these. It counts each one as [`content_omitted`](limits.md#whats-counted).

| Harness | Names | Seen in a trial |
| --- | --- | --- |
| Claude Code | `prompt`, `prompt_text`, `user_prompt`, `response`, `tool_input`, `tool_parameters`, `full_command`, and the span event `tool.output` | Each one once turned on, and none by default |
| Claude Code | `bash_argv0`, which is a part of a command, `bash_command`, `file_path`, `content`, `output`, `diff`, `new_context`, `system_reminders`, `system_prompt_preview`, `user_system_prompt`, `response.model_output`, `hook_definitions`, `hook_matcher`, and the event `system_prompt` | [Documented](https://code.claude.com/docs/en/monitoring-usage#traces-beta), or not seen with marked text |
| Codex | `arguments`, `output`, and `prompt` | `arguments` and `output` with default settings, `prompt` once turned on |
| Codex | `response` and `rationale`, which [`log_agent_responses`](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/otel/src/agent_response.rs) and [`log_guardian_assessments`](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/otel/src/guardian_assessment.rs) add | Read in the source only |

The listed names apply to every harness. With `arguments` and `output` removed, Codex's [log event for a tool](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/otel/src/tool_result.rs), which has the arguments whole and 2 KiB of the output, still says which of Codex's own tools ran, how long it took, and whether it worked.

**Open item for agy.** The native exports in the [trial](trials.md#agy) lacked the markers for the prompt, tool output, and provider error text. The inventory leaves the fields for those values unidentified. `error.type` is an observed error category. Before enabling export, exercise those four values with distinct markers in both modes and add any confirmed prompt and tool fields to the content list. Check any confirmed error text against the shared error rules and the body and secret filters.

**A new content field passes until somebody sees it,** also without `include`, when a version of a harness puts content under a name that no list has. Only the [test with the real programs](trials.md#tests-that-the-pieces-bring) catches it, before the image takes that version, and only if a run of the test fills the field.

### Request and response bodies

Bodies never pass, also not with `include`. The list has Claude Code's `api_request_body` and `api_response_body` events, which go as a whole, and the keys `body` and `body_ref`.

## Types of known fields

**The receiver checks known fields against their type** (proposed). Recordings of the versions in the image, such as the [trials](trials.md), supply the names. For each one, [`observability-018`](../../../../../rules/engineering/observability.yaml#observability-018) requires the receiver to record only what the [value type](../../engineering/architecture/observability/instrumentation.md#values-of-flags-and-arguments) allows. Only the error message gets the proposed exception for error text.

| A known field's type | Such as | What the server records |
| --- | --- | --- |
| Yes or no, a number, a duration, a size, a version | Counts of tokens, durations, `success` | The value |
| One of a fixed list | `decision`, `tool_name`, `model` | A listed value, or `other` |
| An address | An endpoint | The scheme and the host |
| A command | `full_command`, `bash_command` | Only its word count |
| A folder, a file, any other text, or a secret | `file_path`, `prompt`, `tool_input`, `user.email` | Only that it's there |
| Error text | The message in `error`, `error.message`, or a span status | The text, after the filter, and cut |

If a value doesn't fit its type, or a known name doesn't have a type, the server puts `[present]` in place of the value. It keeps a record's own body if that's the name of an event that it knows. Any other body of such an event becomes `[present]` too. For an event that isn't on a list, the body passes.

## New names

**The server counts the names that it doesn't know, and passes them** (proposed). A name is new if it isn't among the known names and none of the three lists has it. That covers keys, and the names of events and spans.

- **The counter is `afakt.telemetry.workload.unlisted`,** with `afakt.harness` and the signal as its labels. A name comes from the workload, so it's never a label, as [`observability-008`](../../../../../rules/engineering/observability.yaml#observability-008) says.
- **The name shows up in the server's own log,** in one line at the level info, with the harness, its `service.version`, and the instance. The server filters the name first and cuts it at 128 bytes. The field itself is in the store with the record.
- **Limits bound the names.** The server logs each name once after its start, at most 500 of each harness, and at most 50 that one instance brought first. Past a bound it only counts, and says so in one line. One workload then can't use up the room for the others.

## Error text

**Error text passes, also with `omit`,** after the filter and cut at 1 KiB, with `include` too. It says why a run failed. In Claude Code it's in `error`, on the `api_error` event, on a request's span, and on a tool, and in a span status's message. Codex has it in `error.message`.

Such a text can contain:

- a part of the prompt
- the path of a file
- the name of the account or of the organization
- a request header that the provider repeats, the one with the token included

In [trials](trials.md#content), the stand-in provider repeated its request in an error. Claude Code and Codex then sent the headers, the made-up token, and the prompt, in 4,864 characters from Claude Code and 1,979 from Codex. The token stood near the start, inside the first 1 KiB. Only the filter keeps it out, then, and not the cut. [Choice 1](index.md#decisions-to-make) puts error text before the operator.

## Secrets

afakt never gives a workload the provider's credential, and the guest has only a placeholder for a [brokered credential](../0009-credential-brokering/index.md). Still, a provider that repeats a request can put the credential into an answer, and from there into telemetry. afakt doesn't search model answers for it, as before.

**The server runs a filter for secrets over whatever passes, before the queue to the collector.** It covers each key, each string and byte value, each name, each record's body, and each span status's message. **It runs before the cut at 1 KiB,** because a pattern can miss the half of a token that a cut leaves. Each match becomes `[redacted]`, and `afakt.telemetry.workload.redacted` counts it. It looks in this order:

1. **The values that the server put in for this instance,** and those of its current sign-in. These are the sign-in's token or the API key, also after `Bearer`, and in base64. This check is exact, and matters most.
2. **afakt's own tokens and placeholders,** by their start, `afakt_`.
3. **Known patterns,** for keys of providers, tokens of GitHub, JSON Web Tokens, private keys, and passwords in URLs. A brokered placeholder for GitHub looks like such a token.
4. **The value after the name of a header:** `authorization`, `proxy-authorization`, `x-api-key`, `x-goog-api-key`, `cookie`, or `set-cookie`, in a text, or as a key. This step also takes `placeholder`, the word that stands for a sign-in's token in a workload.

**The model gateway's module does the exact check** (proposed), and hands no secret to `harnesstelemetry`. It takes a text and the instance, and returns where the text has a run of 12 bytes or more of one of the secrets. A run of 12 also finds a token that a harness or a provider has cut. If the check fails, the server doesn't pass the export on: it answers 503, and the proxy sends it again.

**The check needs to know which instance each model request came from.** Today the model route passes the workload's ID and LLM profile to the gateway. [The exact check waits](steps.md#the-instance-on-the-model-route) until the gateway also gets the authenticated instance.

**The check doesn't wait for a first model request.** For each instance, it starts from the current sign-in in the store, which the server finds through the LLM profile that the instance started with. This matters after a server restart, when the gateway's memory is empty and proxies still send exports from before. Before forwarding a model request, the gateway records any credential it puts into that request against the authenticated instance. It keeps those values in memory until the instance ends or the server restarts (proposed). A token that it renewed during a run then still counts. The server refuses exports after the end.

**The filter doesn't find everything:**

- a secret that matches no pattern and that the server didn't put in, such as one in the workload's files or environment, or a [brokered credential](steps.md#later-work) that the proxy adds
- another encoding, such as hexadecimal, percent-encoding, compression, or base64 of a longer text that has the token inside
- a part shorter than 12 characters, or a token split over two fields or records
- after a server restart, a token that the server had replaced before it, unless a pattern matches it
- what isn't a secret, such as a prompt or a path

## `omit`, `include`, and a hostile task

**Until `telemetry_content` exists, every launch is `omit`.** With `omit`, the server removes the [names of prompts and tool content](#prompts-and-tool-content). Content can still arrive in [error text](#error-text) or under a new name, and a task can write it anywhere.

**With `include`, the same types apply** (proposed). The server no longer removes the names of prompts and tool content, and records each one only as its [type](#types-of-known-fields) allows. A command in `full_command` or `bash_command` gives its word count. Any other name, such as for a prompt, an answer, a tool's output, or a file's path, gives `[present]`. No text of a prompt or of tool content arrives by those names, and bodies never do.

Recording the text itself takes a further change to [`observability-018`](../../../../../rules/engineering/observability.yaml#observability-018). The design of `include` has to propose that change, and say which content switches a launch sets. The operator then rules on it.

**`omit` covers what the recordings show the harnesses sending, not a hostile task.** A task can write any text into an unknown field or an error message. By adding a field of its own, or by encoding a secret, it gets past the lists and the filter.

## Identity

The server sets the identity, whatever the workload claims. It starts from the instance that the [token](path.md#the-token) names.

| Attribute | Where | From |
| --- | --- | --- |
| `service.name` | Resource | A table in the code, by the provider of the instance's LLM profile: `claude-code` for `claude-code`, `codex_exec` for `codex`, and `antigravity` for `agy` (proposed) |
| `deployment.environment.name` | Resource | The server's |
| `afakt.workload.id`, `afakt.workload.instance.id` | Each record and span | The instance that the token names, in the server's records |
| `afakt.agent.id`, `afakt.agent_launch.id` | Each record and span | The launch that's bound to the instance, if there is one |
| `afakt.harness` | Each record, span, and metric point | `claude`, `codex`, or `agy`, from the profile |

- **`codex_exec` is the name that Codex gives itself in `codex exec`.** It's Codex's originator, which [`codex exec` sets](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/exec/src/lib.rs#L322) and Codex [uses as `service.name`](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/core/src/otel_init.rs#L177-L178). A query by that name then finds runs of `codex exec` inside and outside afakt.
- **The agy trial recorded `antigravity` as the native `service.name`.** The server sets it from the profile, even when an export claims another name.
- **The server replaces each trace ID,** in spans, records, and links, with a hash of the instance and the harness's own ID. Spans and logs of one run stay together, and a workload can't add to a trace of the server or of another workload.
- **A time outside the instance's life,** with 5 minutes to spare on each side, becomes the time of arrival.
- **The harness's own claims stay on records and spans,** such as `session.id`, `conversation.id`, and `organization.id`, each as its [type](#types-of-known-fields) allows. afakt doesn't rely on them.
- **[Codex's source](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/otel/src/events/shared.rs) shows `user.email` on session log events when the account's data has it.** The server records its presence. Under [choice 1](index.md#decisions-to-make), a copy of the address can still pass in error text or an unknown field. No trial used a signed-in account. [Claude Code's documentation](https://code.claude.com/docs/en/monitoring-usage#standard-attributes) also describes the field.

## Labels and series

Grafana Loki makes [a default list of resource attributes into index labels](https://grafana.com/docs/loki/latest/send-data/otel/). It has `service.name`, `service.namespace`, `service.instance.id`, `deployment.environment.name`, `container.name`, and keys that start with `cloud.` or `k8s.`. Of those, only `service.name` and `deployment.environment.name` pass, so with that default, logs get two index labels: `service_name` and `deployment_environment_name`. A Loki that's set up otherwise can make more.

Grafana Mimir [makes `service.name` into the label `job` and `service.instance.id` into `instance`](https://grafana.com/docs/mimir/latest/configure/configure-otel-collector/), and afakt doesn't set the second. It puts the other resource attributes on the series `target_info`, and can be set to put them on each series. Those are labels too. For that reason, resource attributes have a closed list on every signal: `service.version` is a version of the image's programs or `other`, and `os.type` is `linux` or `other`.

**A span's name comes from the workload.** Tempo's metrics generator, if the operator runs it, [makes the span's name a label](https://grafana.com/docs/tempo/latest/metrics-from-traces/span-metrics/span-metrics-metrics-generator/). That label isn't bounded by afakt, only by the [rate](limits.md#limits) and by the generator's own limit on series.

**Each key that a metric point keeps has its list of values in the code,** as [`observability-008`](../../../../../rules/engineering/observability.yaml#observability-008) says. Any other value is `other`. A key without such a list stays off metric points, and is only on log records and spans. These are the first lists (proposed):

| Key | Harness | Values |
| --- | --- | --- |
| `model` | Claude Code and Codex | A list of model names. Any other is `other` |
| `type` | Claude Code | `input`, `output`, `cacheRead`, `cacheCreation`, `added`, `removed`, `user`, `cli` |
| `query_source` | Claude Code | `main`, `subagent`, `auxiliary`, `plugin_model_complete`, `plugin_model_classify` |
| `effort` | Claude Code | `low`, `medium`, `high`, `xhigh`, `max` |
| `speed` | Claude Code | `fast` |
| `start_type` | Claude Code | `fresh`, `resume`, `continue`, `agents_view` |
| `decision` | Claude Code | `accept`, `reject` |
| `source` | Claude Code | `config`, `hook`, `user_permanent`, `user_temporary`, `user_abort`, `user_reject` |
| `tool_name` | Claude Code | `Edit`, `Write`, `NotebookEdit` |
| `token_type` | Codex | `total`, `input`, `cached_input`, `cache_write_input`, `output`, `reasoning_output` |
| `tool` | Codex | The names of Codex's own tools |
| `success` | Codex | `true`, `false` |
| `status` | Codex | HTTP status codes that the code names, and `complete`, `failed`, `ready`, `success`, `upserted` |
| `kind` | Codex | The names of the provider's streamed events, and `snapshot` |
| `afakt.harness` | Claude Code and Codex | `claude`, `codex` |

Claude Code's values are the [documented ones](https://code.claude.com/docs/en/monitoring-usage#available-metrics-and-events). Every other key goes, such as `session.id`, `user.id`, `terminal.type`, and the names of skills, plugins, and Model Context Protocol (MCP) servers.

**A new model name gets into the list with a change to the code,** and counts from the server version that has it. Until then, wherever the server accepts `model`, it records the value as `other`.

**A histogram's bucket bounds become the label `le`.** The code also states the bounds of each histogram, and the server refuses a point with other bounds.

The trial recorded only logs and spans from agy. The metric allowlist covers Claude Code and Codex.

**The server adds the points up.** Without a session in a label, two runs share a series. Claude Code and Codex send deltas by default, and the server keeps a running total for each series and sends the totals every 10 seconds. A restart starts them at zero. The server refuses a point that isn't a delta. The managed settings [pin Claude Code's deltas](harness-settings.md#files), but a user of Codex can change them, and then that run has no metrics. The server drops Codex's exponential histograms, because each of them also came with fixed buckets in the trial.

**A run can make only a limited number of series.** It adds one only for a set of label values that nobody has sent before. One instance can add 500, and the server keeps 3,000.

With these lists, the points of one trial run made 91 series for Codex and 7 for Claude Code. A store counts more, because a histogram is one series for each bucket.
