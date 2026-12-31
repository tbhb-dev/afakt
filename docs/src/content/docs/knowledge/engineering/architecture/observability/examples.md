---
type: Architecture
title: Good and bad telemetry
description: A bad and a good example for each kind of code that logs, starts a span, or counts, with the check that refuses the bad one.
x-afakt-id: 01majc95ctfx2rf05z85d2wesp
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T17:31:59Z"
tags: [afakt, observability, architecture]
sidebar: {label: Examples, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Good and bad telemetry

These examples go with the [observability standard](../../../../../../rules/engineering/observability.yaml) and [How afakt records telemetry](instrumentation.md). `faults.Call` and `faults.Retry` record a span and a duration if their options have a `Telemetry`. On main today, the image downloads of local workloads have one. If a person has chosen a collector, [it gets both](instrumentation.md#sending-to-a-collector). Nobody has built the other shared wrappers. Once they all work, each pair becomes a test case for its check.

## An error that goes up

**Bad:** it's logged here, and again by each caller. The message has the ID in it, so no query finds all cases.

```go
if err != nil {
	slog.Error(fmt.Sprintf("boot of %s failed: %v", id, err))
	return err
}
```

**Good:** it goes up with its fault. The wrapper at the boundary logs it once.

```go
if err != nil {
	return faults.Wrap(faults.GuestBootFails, id, err)
}
```

**Check:** a lint rule refuses code that logs an error and returns it.

## A log line

**Bad:** the global logger doesn't know the request, so the line has no trace ID. The folder may hold a person's name.

```go
slog.Info("workload started in " + dir)
```

**Good:** the logger comes from the caller, and the context has the trace. The ID is an attribute.

```go
s.log.InfoContext(ctx, "workload started", "afakt.workload.id", id)
```

**Check:** `sloglint` refuses the global logger, a call without a context, and a message that isn't fixed.

## A call to another service

**Bad:** this code makes a span and a metric by hand, and retries by hand too. The span fails even if the second try works.

```go
ctx, span := tracer.Start(ctx, "pull "+image)
defer span.End()

err := pull(ctx, image)
if err != nil {
	span.SetStatus(codes.Error, err.Error())
	err = pull(ctx, image)
}
```

**Good:** `Retry` records it all, in the right way.

```go
return faults.Retry(ctx, faults.Options{
	Operation: "image.pull", Subject: registry, Limit: time.Hour, Tries: 3,
	Again: []faults.Fault{faults.ImageRegistryUnreachable, faults.ImageDownloadSlow},
	Fault: faults.ImageRegistryUnreachable, Reporter: reporter, Telemetry: telemetry,
}, pull)
```

**Check:** `depguard` refuses the OpenTelemetry packages outside the wrappers.

## A command

**Bad:** the arguments may contain a secret. If the server is away, nobody ever sees this.

```go
ctx, span := tracer.Start(ctx, strings.Join(os.Args, " "))
defer span.End()
```

**Good:** nothing to write. The wrapper around all commands does it, with the fixed name of the command.

```go
return s.client.CreateWorkload(ctx, spec)
```

**Check:** a test runs each command with a known secret as an argument, and looks for it in the output. It also looks for the command's span.

## A flag

**Bad:** it's plain text. That means each command checks it by itself, and nobody knows if it's safe to record.

```go
format := cmd.Flags().String("format", "", "Output format")
```

**Good:** the type has the list of values. It refuses others, and says that telemetry may have them.

```go
var format cmdutil.OutputFormat

cmd.Flags().Var(&format, "format", "Output format")
```

**Check:** a lint rule refuses flags of plain text. A test gives each type a known secret, and looks for it in the output.

## A workflow

**Bad:** after a restart, Temporal runs this code again. That counts and logs the launch twice.

```go
launches.Add(context.Background(), 1)
slog.Info("launch started")
```

**Good:** the Temporal logger is silent while the code runs again, and the interceptor counts.

```go
workflow.GetLogger(ctx).Info("launch started")
```

**Check:** `workflowcheck` and `depguard` refuse other loggers and meters in workflow code.

## A metric

**Bad:** each launch makes a new series, until the store is full.

```go
duration.Record(ctx, seconds, metric.WithAttributes(attribute.String("launch", id)))
```

**Good:** the label is a type with three values. The ID is on the span.

```go
duration.Record(ctx, seconds, outcome.Attribute())
```

**Check:** the shared code takes only label types that list their values, so a string doesn't compile.

## A long-running workload

**Bad:** nobody sees this span until the workload ends, which may take days. If the process crashes, nobody ever does.

```go
ctx, span := tracer.Start(ctx, "workload")
defer span.End()

return supervisor.Wait(ctx)
```

**Good:** each change is a log line of its own, and shows at once.

```go
s.log.InfoContext(ctx, "workload started", "afakt.workload.id", id)
err := supervisor.Wait(ctx)
s.log.InfoContext(ctx, "workload ended", "afakt.workload.id", id, "process.exit.code", exitCode(err))
```

**Check:** only a reviewer sees this.

## Telemetry from a workload

**Bad:** the worker believes what the workload says about itself, so one workload can pass for another.

```go
return collector.Send(ctx, received)
```

**Good:** the worker knows who owns the connection, and writes that over the claim.

```go
return collector.Send(ctx, received.From(connection.WorkloadID()))
```

**Check:** the collector's method accepts only data with an owner, so the bad way doesn't compile.
