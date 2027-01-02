---
type: Architecture
title: How afakt records telemetry
description: When code in afakt starts a span or writes a log line, when it counts something, and which wrappers do that.
x-afakt-id: 01majc95ctfb08y24ar1qdxdjj
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:53:37Z"
tags: [afakt, observability, architecture]
sidebar: {label: In code, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# How afakt records telemetry

Most code in afakt never has to think about telemetry. A small set of shared wrappers record what goes in and out of each process. This page says what they do, and what's left for everyone else.

## The wrappers

| Wrapper | Around | Records |
| --- | --- | --- |
| HTTP middleware | Each request that a server receives | A span, one log line at the end, and a count and a duration |
| [`faults.Call` and `faults.Retry`](../fdir/resilience.md) | Each call that leaves the process | [A span and a duration for each call](#calls-that-leave-the-process) |
| [Temporal interceptors](../fdir/workflows.md#who-reports) | Each workflow and activity | A span, a count, and a duration |
| Command wrapper | Each command of `afakt` and afakt's other programs | A span, with the command's name, its exit code, and the version. It starts the trace that the server goes on with. |
| [Agent launch records](#agent-launches) | Each agent launch in the server | A span and a log line when it's accepted and when it ends |
| A function for a slow step (proposed) | A slow step inside one of those | A span |

One wrapper per boundary is enough. The same one also has the deadline, the tries, and the fault, so nobody can add one and forget the other.

**The wrappers come first (proposed).** Generated lists of attributes, own linters for errors, and the order in which the collector drops records come after them.

### Calls that leave the process

`faults.Call` and `faults.Retry` record to the `Telemetry` in their options, if there is one. On main today, only the calls to an image registry have one, in `afakt workload create --local` and `afakt workload run --local`. [Sending to a collector](#sending-to-a-collector) says when that leaves the computer.

Each call has one span, whatever its number of tries. The span has the name of the operation, such as `vmimage.resolve`, and the kind `client`. The histogram `afakt.call.duration` measures the same call in seconds, including all tries and the waits between them. It also has the count.

| Attribute | Value | Span | Histogram |
| --- | --- | --- | --- |
| `afakt.call.operation` | The fixed name of the operation | Yes | Yes |
| `afakt.call.outcome` | One of the four outcomes | Yes | Yes |
| `error.type` | The fault's name, or `failure` for an error without one. Only a failed call has it. | Yes | Yes |
| `afakt.call.subject` | The other side of the call, such as a registry's host | Yes | No, because it can have any value |
| `afakt.call.tries` | The number of tries | Yes | No |

| Outcome | Means |
| --- | --- |
| `ok` | The first try worked |
| `recovered` | A later try worked |
| `failed` | The call gave up, or a try panicked. Only then does the span have the status of an error, with `error.type` as its description. |
| `canceled` | The caller canceled, and no try had worked. A cancel during the last reports comes too late. |

`faults` refuses a call inside another one before its first try, so that one has no span.

### Agent launches

The server records each agent launch when it accepts it, and again when it gets its result. At the accept, the span `agent_launch.accept` is a child of the request's span, if there is one. Its W3C `traceparent` goes into the database with the launch, so that `agent_launch.end` joins the same trace, also after a restart. Both spans are short, and nothing is open while the agent runs. A log line goes with each of them, `agent launch accepted` or `agent launch ended`. It has the `trace_id` if there's a trace.

Without a collector, the acceptance line has the request's trace ID. The completion line has that ID when the request includes a valid `traceparent`.

A span and its line have these attributes, as far as the launch has them:

| Attribute | Value |
| --- | --- |
| `afakt.agent_launch.id` | The launch |
| `afakt.agent_launch.harness` | `claude`, `codex`, or `agy` |
| `afakt.agent_launch.effort` | The effort in the request |
| `afakt.repository.host` | The host of the repository, as [an address](#values-of-flags-and-arguments) allows, and never its path |
| `afakt.workload.id` | The workload, at the end |
| `afakt.worker.id` | The worker, at the end |
| `afakt.agent_launch.outcome` | `succeeded`, `failed`, `cancelled`, `timed-out`, or `lost`, at the end |
| `process.exit.code` | The harness's exit status, at the end |
| `error.type` | At the end of a failed launch: the code of a refused workload, such as `image-not-found`. Without a refusal, the outcome |

A `failed`, `timed-out`, or `lost` launch is a failure. Its `agent_launch.end` has the status of an error, with `error.type` as its description, and the line has the same `error.type`. A `succeeded` or `cancelled` launch has neither.

Leave the prompt, the output, the reason and message of a launch, the text of an error, tokens, and URLs out of these spans and their two lines. Only the code of a refused workload, which is also its reason, goes into `error.type`. A refused workload also gets the warning `no workload for an agent launch`, with the launch's ID and the reason, such as `image-not-found`. It leaves out the text of the error, which can have the registry's text.

Only the step that saves a result records it, so a retried activity doesn't record it twice. A server that ends between the two [loses that record](../../faults/telemetry-lost.md).

The spans go to the collector as [the records of the server](#records-of-the-server-and-worker) do.

### Sending to a collector

The address of the collector comes from the person who runs the command. If `OTEL_EXPORTER_OTLP_ENDPOINT` is empty or missing, afakt starts nothing and connects to nothing. With an `http` or `https` URL, `internal/support/telemetry` sends the spans and the histogram to that address over gRPC. With `http`, they aren't encrypted. This is what goes out:

- **For each call,** the operation, the subject, the number of tries, the outcome, and the name of the fault, as in the table of attributes. The start and the end are there too.
- **In the histogram,** the durations with their labels, as in the same table, but not the subject. It also has the trace ID and span ID of some calls, as examples.
- **With both,** the name `afakt`, its version, and the Go package that recorded them.
- **What the person adds** with OpenTelemetry's own variables, such as `OTEL_RESOURCE_ATTRIBUTES`. The headers in `OTEL_EXPORTER_OTLP_HEADERS` often hold a token, and they go out unencrypted too if the address starts with `http`.

The subject is the host name of the registry, also for a private one. The name of the image, the workload's ID, its command, and the text of an error stay on the computer. A user name and a password in the address do, too.

afakt connects only after a call.

- **Spans** go out in the background while the command runs, and the rest when it ends.
- **The histogram** goes out once, when the command ends, also after Ctrl-C. `afakt workload run` ends with its workload, so the durations of its downloads can arrive hours after them.

### Records of the server and worker

`afakt-server-next` and `afakt-worker-next` read the same variable, which takes the URL of the collector's gRPC port. `internal/platform/telemetry` makes their one logger, on OpenTelemetry's [`otelslog` bridge](https://pkg.go.dev/go.opentelemetry.io/contrib/bridges/otelslog). Without the variable, the logger writes to standard error only, and nothing connects. With it, each program sends this straight to that address:

- **Each log record** that the logger writes, at the level of `--log-level`, as a log record of the OpenTelemetry Protocol (OTLP). It has the message, the level, the time, and the values of the line on standard error. It also has the trace ID and span ID, if a span was active. Values can be IDs, addresses, paths, and the text of an error.
- **Agent claims in request logs.** The server's listener for people's commands adds claims from the [`Afakt-Agent` header](../../../rfcs/0027-af-sign-in-and-attribution/attribution.md#the-header) to the request's completion line. The local log keeps the claimed session and subagent IDs beside their hashes. The collector gets both hashes and gets `[present]` for the IDs, model, surface, and any harness outside the form of the [commit trailers](../../guides/commit-identity.md).
- **Spans and metrics about [requests](#requests-of-the-server-and-worker).** Spans go out in batches while the program runs. Metrics go out every 60 seconds and at the stop, once something has recorded one. `OTEL_METRIC_EXPORT_INTERVAL` changes the interval, in milliseconds.
- **With each of these,** the name of the program as `service.name`, its version, and what the person puts into `OTEL_RESOURCE_ATTRIBUTES` and `OTEL_EXPORTER_OTLP_HEADERS`.
- **With log records,** also `deployment.environment.name`. It's `production`, unless `OTEL_RESOURCE_ATTRIBUTES` sets another one.

Lines that go past this logger stay on standard error. That includes calls to the global logger, and the error that ends a program.

An `http` address leaves records unencrypted, and an `https` one encrypts them. [The boundary](../../security/boundaries/command-to-telemetry-collector.md) says what that means.

### Requests of the server and worker

`afakt-server-next` records requests on the API, worker API, workload API, and health listeners. `afakt-worker-next` records requests on its local API and health listeners. This includes refused requests and ones that no route takes. The web UI's listener and the GitHub webhook listener don't record requests this way.

| Record | Holds |
| --- | --- |
| Span, of the kind `server` | The route's pattern as its name, or `unmatched`. The method, the route and the status of the answer, and `error.type` for a failure. A valid `traceparent` of the caller makes the caller's span its parent. |
| Completion line, `request ended` | The same values, the duration in milliseconds, the trace ID, the span ID, and any agent claims logged by the listener for people's commands |
| Histogram `http.server.request.duration` | The duration in seconds, with buckets from 5 ms to 5 minutes. Its only labels are the method, the route, the status and `error.type`. |

Each label has a value from a fixed set. Apart from the agent claims in the completion line, these records don't have the request's path, query, headers or body, the caller's token, or the text of an error.

- **`error.type`** is there for status 500 and above, unless the code of the problem is `Cancelled`. It's that code, or the status for an answer without one. It's `panic` for an answer that a panic cut, and `aborted` for one that the handler broke off, such as a file of a private image that stops before its end. Both count as failures with any status. An answer that never started has no status.
- **A switch of protocols** has status 101.
- **A stream's span and duration** end with the answer, as its completion line does. Until then, the collector has no span of it.
- **Health checks and worker reports** repeat all the time, so their completion lines are at debug unless the status is 400 or above. Their spans and durations go out like any other.
- **A model request** that the gateway handled has the gateway's `model request` line as its completion line, with the same trace ID. The server's own line is at debug. Unlike the records above, the gateway's line has the path for the provider that the guest wrote. That path is one of the fields of the gateway's record of the request, and the line has it in `route`. The line leaves off the path's query, and has at most 300 characters of the path. When the gateway fails with status 500 or above and knows the cause, the line also has an `error` field. The collector gets both fields with the line. The text in `error` is one of these, and no other error's text is there:
  - **The provider gave no answer.** A refused certificate, a refused address, or a network error.
  - **afakt couldn't get the secret.** The error of that failure, which can quote the database or the secret store.

## Spans

**A span is for work that crosses a boundary, or that takes long enough to ask why.** Everything inside belongs to the span that's already there.

| Start a span | Don't start one |
| --- | --- |
| A request, a command, an activity, or a call to something outside. The wrappers do that. | A function inside a package |
| A slow step inside those, such as unpacking an image or booting a machine | Each turn of a loop |
| | Each check of a detector. Only a changed result gets a log line. |

- **Each span has a fixed name,** such as `workload.boot`. The ID of the workload is an attribute.
- **A span lasts minutes at most.** It's sent only when it ends, so a workload that runs for days would be invisible until then. Its start and its stop each have a span, and the workload's ID connects them.
- **A span fails only if the work failed.** If the second try worked, the span is fine. [OpenTelemetry says the same](https://opentelemetry.io/docs/specs/semconv/general/recording-errors/). The first try shows in the number of tries.

## Logs

OpenTelemetry [names the levels](https://opentelemetry.io/docs/specs/otel/logs/data-model/), but doesn't say when to use which. In afakt (proposed):

| Level | Means | Example |
| --- | --- | --- |
| Error | afakt couldn't do something that it should, and has given up | A workload that afakt couldn't delete. It has a fault name. |
| Warn | Something went wrong, and afakt is dealing with it | The connection broke, and it's trying again |
| Info | A change that matters later | A worker connected. A workload started. |
| Debug | Everything else that helps to find a bug. It's off by default. | The answer of a health check |

- **Wrong input isn't an error.** The caller gets one, but for afakt it's a request like any other.
- **Log an error once,** where the code handles it, and don't log it again in code that only returns it. Otherwise one failure looks like five.
- **Keep the message fixed,** and put values into attributes. Then a query finds every case of it.
- **Info isn't for progress.** If a line would appear again and again, seconds apart, it's a metric or debug.

## Metrics

**Count what somebody would act on.** Each metric has a question that it answers, and the change that adds it says which.

- **The wrappers give each boundary a count and a duration,** by route, dependency, or activity, and by result.
- **Whatever can fill up gets a gauge,** such as a queue or a disk.
- **A label has a small set of possible values,** and the code knows each one. A fault's name is fine. An ID never is.

## Errors

`error.type` has the same value in the log, the span, and the metric: the fault's name, or the error's code. The message of an error from outside may hold a secret, so it stays out of all three. The Temporal interceptor puts the full text of an error on its span, so afakt's own wrapper replaces the text first. It keeps the error's Temporal type, because retries depend on that.

## Keeping the trace together

| From | To | How |
| --- | --- | --- |
| A command, or the web UI | The server | The `traceparent` header |
| The server | A workflow, and its activities | Temporal headers. The interceptor sets and reads them. |
| The server | A worker | A field in each message |
| A worker | A supervisor | A field in the record that starts it. That record doesn't have one yet. It also needs the address of a collector if someone has set one, because a supervisor doesn't inherit the variable. |
| A supervisor | The guest | A field in each call |
| The LLM gateway | A model vendor | Not at all. The gateway leaves a trace ID that the harness itself sends unchanged, because it isn't afakt's. |

**Workflow code runs again after a restart,** and must not record everything twice. While the code runs again, the Temporal [tracing interceptor](https://pkg.go.dev/go.temporal.io/sdk/contrib/opentelemetry) doesn't start spans for activities, and its metrics handler doesn't count anything. Workflow code uses only the logger that Temporal gives it, and never a tracer or a meter of its own.

**The workflow's own span needs a fixed ID.** The interceptor starts that span again each time (version 1.44.0), and activities from before a restart would lose their parent. For this, it gives the tracer an `IdempotencyKey`, which is the same after a restart. afakt's wrapper makes the span's ID from it. For that, the wrapper has to use the interceptor's `Tracer` interface directly, because the OpenTelemetry package from Temporal (version 0.9.0) doesn't hand the key on.

**Even with the key, a restart can send the span once more.** Because of that, the wrapper exports it only when the workflow ends and this isn't a rerun. A test checks both.

**Work that starts later gets a trace of its own,** such as a schedule or a recovery. It has a link to the trace that caused it. Otherwise a trace would never end.

## Commands

A command sees what the server can't, such as a server that didn't answer, a slow connection, or what happened before the request. For that reason, each command records its own part (proposed):

- **One span for the command,** and one for each call to the server or to another program. The shared wrappers do both.
- **The names of the command and its flags,** and [the values that are safe](#values-of-flags-and-arguments).
- **It goes to the person's own server,** and nowhere else. afakt never tells the people who make it how anyone uses it.
- **When a server doesn't answer, it goes into a file** on the computer, with a limit on its size. `OTEL_EXPORTER_OTLP_ENDPOINT` sends it to a collector instead.
- **It never makes a command slow.** Sending may hold up the end of a command by half a second at most.
- **A command that stays connected,** such as `afakt workload run`, ends its span when the connection stands. Anything later is a log line, and the last one has the exit code.

An error shows the trace ID, so a person can hand it to an agent, and the agent finds all that happened.

## Values of flags and arguments

A value helps to find out what went wrong, but some are secret or private. Being valid isn't enough. A folder is valid, and still says what someone works on. For that reason, each flag or argument has a **type** that decides (proposed). The type reads and checks the value, then says what telemetry gets:

| Type | Example | Recorded |
| --- | --- | --- |
| Yes or no, a number, a duration, a size, a version | `--limit 20` | The value |
| One of a fixed list | `--format json` | The value |
| An ID that afakt made | A workload's ID | The value |
| A name that a person chose | `afakt workload view web` | The ID of what afakt found by that name |
| An address | `https://example.com/a?b=c` | The scheme and the host |
| A folder, a file, or any other text | `--dir` | Only that it's present |
| A command to run | `afakt workload run -- make test` | Only its word count |
| A secret | A token | Only that it's present |

- **Checking comes first,** also for flags that exclude each other and for names that have to exist. afakt never records an invalid value or the text of the error, because that text may repeat the value. Telemetry gets only the code of the check that failed. Someone may have pasted a token into the wrong place.
- **A type that doesn't say anything records only that it's present.** If nobody chooses a rule for it, nothing leaks.
- **Yes or no, and fixed lists, can also be labels of a metric.** Everything else is only on the span.
- **Settings and fields of a request use the same types,** so afakt treats the same value in the same way everywhere.

These types also replace checks that each command does by itself today. `--port` and `--format`, say, are plain text until the command looks at them.

## When sending fails

- **Sending happens in the background,** and has a limit on memory. When that's full, it drops the newest data, as OpenTelemetry's own queue in Go does.
- **`afakt` sends each batch of spans once, and the histogram once,** and says nothing if [that fails](../../faults/telemetry-lost.md).
- **The server and worker send each batch once too.** At the first failure, they write one warning to standard error. The warning says that `OTEL_EXPORTER_OTLP_ENDPOINT` takes the gRPC port, and has the gRPC code, such as `Unavailable`. It leaves out the address and the text of the error.
- **Only the end of a process waits for it.** The server and worker wait for at most five seconds, and a command for half a second (proposed).
- **afakt counts what it drops as a metric,** and a [detector](../fdir/detectors.md) also reads that count directly. It reports `telemetry-lost` (proposed).
