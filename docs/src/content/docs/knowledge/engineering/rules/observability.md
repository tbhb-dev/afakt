---
type: Standard
id: observability
practice: software-development
title: Observability standard
description: Language-neutral rules for where logs, traces, and metrics go, how code records them, and shared attribute names with bounded metric labels.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:1d3ff632d7f571b2
    at: "2026-12-17T16:16:03Z"
---

# Observability standard

## Purpose

Use this standard to make every service's logs, traces, and metrics reach the same backends under the same names. It states where logs go, how a process exports telemetry, and which attribute names and metric labels a service may use.

## Scope

This standard applies to every service, command, and agent run in this repository, in any language. The [Python](python/observability.md) and [TypeScript](typescript/observability.md) pages and rule `web-026` for browsers say how their code exports telemetry. For that, they win over rules 001 to 004, and over 014. Rule IDs use the prefix `observability`.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `observability-001` | `must` | Send the logs of every service to its collector, and keep standard error as a second copy. | One query finds any service's logs, in [embedded and hosted mode](../architecture/observability/index.md#storage), and standard error keeps its copy during a collector outage. | Pull request review |
| `observability-002` | `must` | Export logs as OpenTelemetry Protocol (OTLP) log records, and put the run, request, or delivery identifier in structured metadata rather than in a label. | Stores such as Loki index fewer streams, and a query still finds one run. | Pull request review |
| `observability-003` | `must` | Send traces, metrics, and logs as OTLP to a collector, on [the path for the source](../architecture/observability/index.md#the-path-from-each-source). A program without such a path uses the loopback address (port 4318 for HTTP, port 4317 for gRPC). The collector routes each signal to its backend. | A service doesn't hold a backend address, and the collector is the one place that sets routing and limits. | Pull request review |
| `observability-004` | `must` | If the environment defines `OTEL_EXPORTER_OTLP_ENDPOINT`, send everything there instead. | A host or test run can redirect export without a code change. | Pull request review |
| `observability-005` | `must` | Don't let an export failure fail, block, or slow the work it describes. | The work succeeds when the collector is down. | Pull request review |
| `observability-006` | `must` | Set `service.name` on every resource and `deployment.environment.name` on every log resource. | Stores such as Loki index the environment as a label, and `service.name` identifies the source of each signal. | Pull request review |
| `observability-007` | `must` | Take attribute names from the OpenTelemetry semantic conventions first, and otherwise use a lowercase dotted name under the `afakt.` prefix. | Services that record the same fact use the same name. | Pull request review |
| `observability-008` | `must` | Draw each metric label value from a closed set that the code states, such as a state, an outcome, or a kind. | The number of series has an upper bound, so the metrics store can't run out of room. | Pull request review |
| `observability-009` | `must` | Keep identifiers, such as a session, run, request, user, or branch, out of metric labels, and put them in logs or traces. | An unbounded label creates a new series for each value. | Pull request review and the collector's `delete_key` statements, which drop session identifiers from metric data points |
| `observability-010` | `must` | Keep secrets, credentials, request bodies, and signature headers out of every log record, span attribute, and metric label. | Telemetry leaves the process, so it can't include what the process must protect. | Pull request review |
| `observability-011` | `must` | Log an error once, where the code handles it, and not where the code only returns it. | One failure shows up once, with its full context. | Pull request review |
| `observability-012` | `must` | Use the [levels](../architecture/observability/instrumentation.md#logs) error, warn, info, and debug for what they mean in afakt. | A search for errors finds only what afakt gave up on. | Pull request review |
| `observability-013` | `must` | Mark a span as failed only if its work failed in the end, and set `error.type` to the fault's name or the error's code. | A retry that worked doesn't look like a failure, and all three signals agree. | Pull request review |
| `observability-014` | `must` | Start spans and create metrics only through the [shared wrappers](../architecture/observability/instrumentation.md#the-wrappers). They also have a function for a slow step. | Each boundary records the same facts in the same way. | Pull request review |
| `observability-015` | `must` | Pass afakt's trace on over every connection inside afakt, and never to a service that afakt doesn't run. | One trace shows the whole request, and vendors learn nothing about afakt. | Pull request review |
| `observability-016` | `must` | Never send a fault report, an audit entry, or anything else that afakt can't lose as telemetry only. | A collector outage doesn't hide a fault. | Pull request review |
| `observability-017` | `must` | Treat telemetry from a workload as untrusted. Set its owner and accept only known fields. Limit its size, rate, and number of series, and never start a recovery from it. | A hostile workload can't pass for another one, or make afakt act. | Pull request review |
| `observability-018` | `must` | Record the value of a flag, an argument, a setting, or a request's field only after its check, and only as [its type](../architecture/observability/instrumentation.md#values-of-flags-and-arguments) allows. | Telemetry shows what someone asked for and leaves out secrets and private text. | Pull request review |

**Retired IDs (never reused):** none.

## How it's checked

Reviewers check each change that adds or edits logging, export, or metrics against this page. A review finding cites the rule it breaks. The change states the attribute name, the label's value set, and the export endpoint.

The [examples](../architecture/observability/examples.md) show a bad and a good way for each kind of code. Each rule also gets an automatic check (proposed), together with the shared code that it needs:

| Rule | Automatic check | What only a reviewer sees |
| --- | --- | --- |
| 001 to 004, 006 | The shared setup does it all. A lint rule refuses another exporter or logger. | |
| 005 | A test runs each process with a collector that's away, and with one that never answers. | |
| 007 | The build makes the attribute names from one list. A lint rule refuses others. | If a standard name exists |
| 008, 009 | Labels are types that list their values, so anything else doesn't compile. | If the list is short enough |
| 010 | Secrets have a type that prints as a mask. A test sends a known secret through each path, and looks for it in the output. | A secret in ordinary text |
| 011 | A lint rule refuses code that logs an error and returns it. | An error that's logged in two places |
| 012 | A lint rule refuses the error level unless it has a fault or a code. | If the level fits |
| 013 | The wrappers do it, and have tests. | |
| 014 | `depguard` refuses the OpenTelemetry packages elsewhere. | If the reason is good |
| 015 | A test follows one trace from a command to a workload, and checks that a model request doesn't have afakt's trace ID. | |
| 016 | The interface for reports has no way into the collector. | A new kind of record |
| 017 | The collector accepts only data with an owner, so the wrong way doesn't compile. | |
| 018 | A lint rule refuses flags of plain text, and a test gives each type a known secret and looks for it in the output. | If the type fits |

When a check exists, its rule has it in `enforced_by`. Old code goes on a list that can only get shorter.

Run the shared documentation checks on this page after each edit. Vale checks its prose.

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../rules/engineering/standards.yaml)
- [Configuration standard](../../../../../rules/engineering/configuration.yaml)
- [Go standard](../../../../../rules/engineering/go.yaml)
- [Observability architecture](../architecture/observability/index.md)
- [Repository instructions](../../../../../../../AGENTS.md)
