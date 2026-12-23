---
type: Architecture
title: Telemetry in code
description: When code in afakt starts a span, writes a log line, or counts something, and which wrappers do it.
x-afakt-id: 01majc95ctfb08y24ar1qdxdjj
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T21:17:56Z"
tags: [afakt, observability, architecture]
sidebar: {label: In code, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Telemetry in code

Most code in afakt never has to think about telemetry. A few shared wrappers record what goes in and out of each process. This page says what they do, and what's left for everyone else.

## The wrappers

| Wrapper | Around | Records |
| --- | --- | --- |
| HTTP middleware | Each request that a server receives | A span, one log line at the end, and a count and a duration |
| `faults.Call` and `faults.Retry` (proposed) | Each call that leaves the process | A span for each call, with its tries, and a count and a duration |
| Temporal interceptors | Each workflow and activity | A span, a count, and a duration |
| Command wrapper | Each command of `afakt` and our other programs | A span, with the command's name, its exit code, and the version. It starts the trace that the server goes on with. |

One wrapper per boundary is enough. The same one also has the deadline, the tries, and the fault, so nobody can add one and forget the other.

## Spans

**A span is for work that crosses a boundary, or that takes long enough to ask why.** Everything inside belongs to the span that's already there.

| Start a span | Don't start one |
| --- | --- |
| A request, a command, an activity, or a call to something outside. The wrappers do that. | A function inside a package |
| A slow step inside those, such as unpacking an image or booting a machine | Each turn of a loop |
| | Each check of a detector. Only a changed result is worth a log line. |

- **The name is fixed,** such as `workload.boot`. The ID of the workload is an attribute.
- **A span lasts minutes at most.** It's sent only when it ends, so a workload that runs for days would be invisible until then. Its start and its stop each have a span, and the workload's ID connects them.
- **A span fails only if the work failed.** If the second try worked, the span is fine. [OpenTelemetry says the same](https://opentelemetry.io/docs/specs/semconv/general/recording-errors/). The first try shows in the number of tries.

## Logs

OpenTelemetry [names the levels](https://opentelemetry.io/docs/specs/otel/logs/data-model/), but doesn't say when to use which. In afakt (proposed):

| Level | Means | Example |
| --- | --- | --- |
| Error | afakt couldn't do something that it should, and has given up | A workload that couldn't be deleted. It has a fault name. |
| Warn | Something went wrong, and afakt is dealing with it | The connection broke, and it's trying again |
| Info | Something changed that matters later | A worker connected. A workload started. |
| Debug | Everything else that helps to find a bug. It's off by default. | The answer of a health check |

- **Wrong input isn't an error.** The caller gets one, but for afakt it's a request like any other.
- **Log an error once,** where it's handled. Code that returns it doesn't log it too. Otherwise one failure looks like five.
- **The message is fixed,** and values go into attributes. Then a query finds every case of it.
- **Info isn't for progress.** If a line would appear every few seconds, it's a metric or debug.

## Metrics

**Count what somebody would act on.** Each metric has a question that it answers, and the change that adds it says which.

- **The wrappers give each boundary a count and a duration,** by route, dependency, or activity, and by result.
- **Things that fill up get a gauge:** a queue, a pool, a disk.
- **A label has few possible values,** all of them known in the code. A fault's name is fine. An ID never is.

## Errors

`error.type` has the same value in the log, the span, and the metric: the fault's name, or the error's code. The message of an error from outside may hold a secret, so it stays out of all three.

## Keeping the trace together

| From | To | How |
| --- | --- | --- |
| A command, or the web UI | The server | The `traceparent` header |
| The server | A workflow, and its activities | Temporal's headers. The interceptor sets and reads them. |
| The server | A worker or a supervisor | A field in each message |
| A supervisor | The guest | A field in each call |
| The LLM gateway | A model vendor | Not at all |

**Workflow code runs again after a restart,** and must not record everything twice. Temporal's [tracing interceptor](https://pkg.go.dev/go.temporal.io/sdk/contrib/opentelemetry) starts no span while it does, and its metrics handler counts nothing. So workflow code uses only the logger that Temporal gives it, and never a tracer or a meter of its own.

**Work that starts later gets a trace of its own,** such as a schedule or a recovery. It has a link to the trace that caused it. Otherwise a trace would never end.

## Commands

A command sees things that the server can't: that the server didn't answer, that the connection was slow, or what happened before the request. With `--local`, there's no server at all. So each command records its own part (proposed):

- **One span for the command,** and one for each call to the server or to another program. The shared wrappers do both.
- **The name of the command and of its flags, but never their values.** A value may be a secret, or say what someone works on.
- **It goes to the person's own server,** and nowhere else. afakt never reports to us how people use it.
- **Without a server, it goes into a file** on the computer, with a limit on its size. The same goes for `--local`, and for a server that doesn't answer. `OTEL_EXPORTER_OTLP_ENDPOINT` sends it to a collector instead.
- **It never makes a command slow.** Sending may hold up the end of a command by half a second at most.
- **A command that stays connected,** such as `afakt workload run`, ends its span when the connection stands. What comes later is a log line.

An error shows the trace ID, so a person can hand it to an agent, and the agent finds the whole story.

## When sending fails

- **Sending happens in the background,** and has a limit on memory. When that's full, it drops the oldest data.
- **Nothing waits for it,** except the end of a process. A server waits for at most two seconds (proposed), and a command for half a second.
- **The count of what was dropped is a metric,** and is also read directly by a detector. It reports `telemetry-lost` (proposed).
