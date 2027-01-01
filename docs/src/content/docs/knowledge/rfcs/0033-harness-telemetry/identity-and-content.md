---
type: RFC Page
title: Identity and content
description: Which attributes afakt sets on a harness's telemetry and which it removes, the labels and series that result, how omit holds, and what's done about secrets.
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

The server sets the identity, whatever the workload claims. It starts from the instance that the [token](path.md#the-token) names.

| Attribute | Where | From |
| --- | --- | --- |
| `service.name` | Resource | The provider of the instance's LLM profile: `claude-code` or `codex_exec` |
| `deployment.environment.name` | Resource | The server's |
| `afakt.workload.id`, `afakt.workload.instance.id` | Each record and span | The instance that the token names, in the server's records |
| `afakt.agent.id`, `afakt.agent_launch.id` | Each record and span | The launch that's bound to the instance, if there is one |
| `afakt.harness` | Each record, span, and metric point | `claude` or `codex`, from the profile |

- **Removed from the resource, scope, record, span, event, link, and metric point:** each key that starts with `afakt.`, `deployment.`, `host.`, or `service.`. `service.version` stays, as the harness's claim.
- **The server replaces each trace ID** with a hash of the instance and the harness's own ID. Spans and logs of one run stay together, and a workload can't add to a trace of the server or of another workload.
- **A time outside the instance's life,** with 5 minutes to spare on each side, becomes the time of arrival.
- **The harness's own IDs stay** on records and spans, such as `session.id`, `conversation.id`, and `user.id`. They're claims, and nothing relies on them.

## Labels and series

Grafana Loki makes [some resource attributes into index labels](https://grafana.com/docs/loki/latest/send-data/otel/), and `service.instance.id` is one of them. In Grafana Mimir, that attribute [becomes the label `instance`, and `service.name` becomes `job`](https://grafana.com/docs/mimir/latest/configure/configure-otel-collector/). For those two reasons, afakt doesn't set `service.instance.id` or put an ID on the resource. With Loki's default list, that leaves two index labels: `service_name` and `deployment_environment_name`.

**A metric point keeps only the keys of a list in the code,** one list for each harness, taken from what the versions in the image send. The list has no session, user, or organization. A key takes 64 values, and then `other`. That bounds each set, but the values come from the harness and aren't [a closed set that the code states](../../../../../rules/engineering/observability.yaml#observability-008). The rule needs the same words for a bounded set, if decision 1 stands.

**The server adds the points up.** Without a session in a label, two runs share a series. Claude Code and Codex both send deltas. The server keeps a running total for each series and sends the totals every 10 seconds. A restart starts them at zero. The server refuses a point that isn't a delta. It drops Codex's exponential histograms, because each of them also came with fixed buckets in the trial.

**A run can make only a limited number of series.** It adds one only for a label value that nobody has sent before. One instance can add 500, and the server keeps 3,000.

In the trial, Codex made 147 and Claude Code 7. A store counts more, because a histogram is one series for each bucket.

## Content

**The server removes content, and it's the one place that has to.** The harness settings leave content off, but a task can turn it on, and nothing in Codex's settings leaves out tool arguments. [Its log event has them whole, with 2 KiB of the output](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/otel/src/tool_result.rs). The event itself stays, with the tool's name, duration, and success.

With `omit`, the server removes these fields:

| Harness | Removed | Seen in a trial |
| --- | --- | --- |
| Codex | `arguments`, `output`, and `prompt`. The events that `log_agent_responses` and `log_guardian_assessments` turn on | `arguments` and `output` with default settings, `prompt` once turned on |
| Claude Code | `prompt`, `prompt_text`, `user_prompt`, `response`, `tool_input`, `tool_parameters`, `full_command`, and the event `tool.output` of a span | Each one once turned on, and none by default |
| Claude Code | `file_path`, `new_context`, `system_reminders`, `system_prompt_preview`, `user_system_prompt`, `response.model_output`, `hook_definitions`, `hook_matcher`, the event `system_prompt`, and `error` of a tool | [Documented](https://code.claude.com/docs/en/monitoring-usage#traces-beta), not seen |

- **Request and response bodies never pass,** also not with `include`. Claude Code's `api_request_body` and `api_response_body` events go as a whole, as [`observability-010`](../../../../../rules/engineering/observability.yaml#observability-010) says.
- **The server cuts each other string at 1 KiB,** including span names and the body of a log record. A new field with content leaks no more than that per field.
- **A provider's error text passes,** in `error` of Claude Code's `api_error` and in Codex's `error.message`. It can repeat a part of a request.

**Until `telemetry_content` exists, every launch is `omit`.** With `include`, the launch sets Claude Code's content variables and Codex's `-c otel.log_user_prompt=true`, and the server keeps the fields of the table for that launch.

**`omit` holds against what a harness does by itself, not against a hostile task.** A task can write any text into any field that passes, such as a span's name.

## Secrets

- A workload never gets the provider's credential, and a [brokered credential](../0009-credential-brokering/index.md) is a placeholder in the guest.
- Fields that pass can still contain secrets that the workload does have. A folder's path, the first word of a command (`bash_argv0`), and an error's text are examples.
- **The server replaces text that looks like a known secret** with `[redacted]`, in each string and key, and counts each one. A secret of another kind passes. The list starts with these:
  - provider keys and GitHub tokens
  - JSON Web Tokens and private keys
  - passwords in URLs
- afakt doesn't search model answers for it.
