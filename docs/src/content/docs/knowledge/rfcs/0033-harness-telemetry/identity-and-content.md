---
type: RFC Page
title: Identity and content
description: Which fields of a harness's telemetry afakt accepts, which attributes it sets, the labels and series that result, how omit holds, and what's done about secrets.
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

## Accepted fields

**The server keeps a list for each harness, and drops everything else,** as [`observability-017`](../../../../../rules/engineering/observability.yaml#observability-017) says. Each list is in the code, and has these:

- the resource attributes `service.version` and `os.type`, beside the [identity](#identity) that the server sets
- the scope names
- the event names of log records, such as `api_request` and `tool_result`
- the span names and the names of span events. Codex's list has none, because its [trace exporter stays off](harness-settings.md#files)
- the attribute keys of each event and span
- the metric names, and the [keys and values of their points](#labels-and-series)

**The server drops and counts the rest.** A record, span, or point with a name that isn't listed goes as a whole. Another attribute on a listed one goes by itself. A record's body passes only if it's the name of a listed event. A span status's message, links, trace state, and scope attributes aren't on a list.

**The lists come from what the versions in the image send** (proposed), as recordings of runs like the [trials](trials.md) show it. The server drops what no recording had, until somebody adds it. Before the image takes a new version, the [test with the real programs](trials.md#tests-that-the-pieces-bring) shows what that version sends that's neither on the list nor among the expected drops.

## Identity

The server sets the identity, whatever the workload claims. It starts from the instance that the [token](path.md#the-token) names.

| Attribute | Where | From |
| --- | --- | --- |
| `service.name` | Resource | A table in the code, by the provider of the instance's LLM profile: `claude-code` for `claude-code`, and `codex_exec` for `codex` (proposed) |
| `deployment.environment.name` | Resource | The server's |
| `afakt.workload.id`, `afakt.workload.instance.id` | Each record and span | The instance that the token names, in the server's records |
| `afakt.agent.id`, `afakt.agent_launch.id` | Each record and span | The launch that's bound to the instance, if there is one |
| `afakt.harness` | Each record, span, and metric point | `claude` or `codex`, from the profile |

- **`codex_exec` is the name that Codex gives itself in `codex exec`.** It's Codex's originator, which [`codex exec` sets](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/exec/src/lib.rs#L322) and Codex [uses as `service.name`](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/core/src/otel_init.rs#L177-L178). A query by that name then finds runs of `codex exec` inside and outside afakt.
- **Claims of identity aren't on a list.** That covers each key of the resource, scope, record, span, event, link, and metric point that starts with `afakt.`, `deployment.`, `host.`, or `service.`, except `service.version`, which stays as the harness's claim.
- **The server replaces each trace ID** with a hash of the instance and the harness's own ID. Spans and logs of one run stay together, and a workload can't add to a trace of the server or of another workload.
- **A time outside the instance's life,** with 5 minutes to spare on each side, becomes the time of arrival.
- **The harness's own IDs are on the lists** for records and spans, such as `session.id`, `conversation.id`, and `user.id`. They're claims, and nothing relies on them.

## Labels and series

Grafana Loki makes [a default list of resource attributes into index labels](https://grafana.com/docs/loki/latest/send-data/otel/). It has `service.name`, `service.namespace`, `service.instance.id`, `deployment.environment.name`, `container.name`, and keys that start with `cloud.` or `k8s.`. Of those, only `service.name` and `deployment.environment.name` pass, so with that default, logs get two index labels: `service_name` and `deployment_environment_name`. A Loki that's set up otherwise can make more.

Grafana Mimir [makes `service.name` into the label `job` and `service.instance.id` into `instance`](https://grafana.com/docs/mimir/latest/configure/configure-otel-collector/), and afakt doesn't set the second. It puts the other resource attributes on the series `target_info`, and can be set to put them on each series. Those are labels too. For that reason, `service.version` on a metric export is a version of the image's programs or `other`, and `os.type` is `linux` or `other`.

**Each key that a metric point keeps has its list of values in the code,** as [`observability-008`](../../../../../rules/engineering/observability.yaml#observability-008) says. Any other value is `other`. A key without such a list stays off metric points, and is only on log records and spans. These are the first lists (proposed):

| Key | Harness | Values |
| --- | --- | --- |
| `model` | Both | A list of model names. Any other is `other` |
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
| `afakt.harness` | Both | `claude`, `codex` |

Claude Code's values are the [documented ones](https://code.claude.com/docs/en/monitoring-usage#available-metrics-and-events). Every other key goes, such as `session.id`, `user.id`, `terminal.type`, and the names of skills, plugins, and Model Context Protocol (MCP) servers.

**A new model name gets into the list with a change to the code,** and counts from the server version that has it. Until then, its points say `other`, and its log records and spans have the real name.

**A histogram's bucket bounds become the label `le`.** The code also states the bounds of each histogram, and the server refuses a point with other bounds.

**The server adds the points up.** Without a session in a label, two runs share a series. Claude Code and Codex both send deltas. The server keeps a running total for each series and sends the totals every 10 seconds. A restart starts them at zero. The server refuses a point that isn't a delta. It drops Codex's exponential histograms, because each of them also came with fixed buckets in the trial.

**A run can make only a limited number of series.** It adds one only for a set of label values that nobody has sent before. One instance can add 500, and the server keeps 3,000.

With these lists, the points of one trial run made 91 series for Codex and 7 for Claude Code. A store counts more, because a histogram is one series for each bucket.

## Content

**The server removes content, and it's the one place that has to.** The harness settings leave content off, but a task can turn it on, and nothing in Codex's settings leaves out tool arguments. [Its log event has them whole, with 2 KiB of the output](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/otel/src/tool_result.rs). The event itself stays, with the tool's name, duration, and success.

With `omit`, these fields aren't on a list:

| Harness | Not accepted | Seen in a trial |
| --- | --- | --- |
| Codex | `arguments`, `output`, and `prompt`. The events that `log_agent_responses` and `log_guardian_assessments` turn on | `arguments` and `output` with default settings, `prompt` once turned on |
| Codex | `error.message` | In failed connections, without marked text |
| Claude Code | `prompt`, `prompt_text`, `user_prompt`, `response`, `tool_input`, `tool_parameters`, `full_command`, and the event `tool.output` of a span | Each one once turned on, and none by default |
| Claude Code | `error` of the `api_error` event and of a request's span, and a span status's message | After an API error, with default settings |
| Claude Code | `file_path`, `new_context`, `system_reminders`, `system_prompt_preview`, `user_system_prompt`, `response.model_output`, `hook_definitions`, `hook_matcher`, the event `system_prompt`, and the other fields with an error's message, such as `error` of a tool | [Documented](https://code.claude.com/docs/en/monitoring-usage#traces-beta), not seen |

- **Error text doesn't pass,** because a provider's error can repeat a part of a request, which [`observability-010`](../../../../../rules/engineering/observability.yaml#observability-010) keeps out. The error's type and status code stay: `status_code` of `api_error`, `error.type` and `error_class` of the request's span, and Codex's `http.response.status_code`. Codex's events didn't have a type. The provider or program chooses a type's name. The server keeps the names that the code has, and writes `other` for the rest (proposed).
- **Request and response bodies never pass,** also not with `include`. Claude Code's `api_request_body` and `api_response_body` events go as a whole.
- **The server cuts each string that passes at 1 KiB.**

**Until `telemetry_content` exists, every launch is `omit`.** With `include`, the launch sets Claude Code's content variables and Codex's `-c otel.log_user_prompt=true`, and the server adds the fields of the table to the lists for that launch.

**`omit` holds against what a harness does by itself, not against a hostile task.** A task can write any text into any field that passes, such as a tool's name.

## Secrets

- A workload never gets the provider's credential, and a [brokered credential](../0009-credential-brokering/index.md) is a placeholder in the guest.
- Fields that pass can still contain secrets that the workload does have. The first word of a command (`bash_argv0`) and a tool's name are examples.
- **The server replaces text that looks like a known secret** with `[redacted]`, in each string and key, and counts each one. A secret of another kind passes. The list starts with these:
  - provider keys and GitHub tokens
  - JSON Web Tokens and private keys
  - passwords in URLs
- afakt doesn't search model answers for it.
