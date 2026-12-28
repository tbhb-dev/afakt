---
type: Architecture
title: Good and bad fault handling
description: A bad and a good example for each place where a fault can start, with the check that refuses the bad one.
x-afakt-id: 01maj9n74kf5f9trazmtd03kgv
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T16:52:21Z"
tags: [afakt, faults, architecture]
sidebar: {label: Examples, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Good and bad fault handling

These examples go with the [fault handling standard](../../../../../../rules/engineering/fault-handling.yaml). They use the [shared code](reports.md#the-faults-package), which exists only in part. Once it's complete, each pair becomes a test case. The check has to refuse the bad one, and accept the good one. Today, only `//:fault_handling_test` and `workflowcheck` exist among the lint rules and shared tests below. Checks that need the most work, such as an analyzer that follows calls through the code, come only after simpler ones have missed a real case.

## In a subsystem of the server

**Bad:** it tries forever, always after the same time. Only the log knows.

```go
for connect(ctx) != nil {
	slog.WarnContext(ctx, "NATS is down")
	time.Sleep(time.Second)
}
```

**Good:** the call has limits, and `Retry` reports each state. `connect` names the fault in its error. `Again` lists the faults that another try can fix, and `Fault` is for the limit.

```go
return faults.Retry(ctx, faults.Options{
	Operation: "nats.connect", Subject: subject, Limit: time.Minute, Tries: 3,
	Again: []faults.Fault{faults.NATSDown}, Fault: faults.NATSDown, Reporter: reporter,
}, connect)
```

**Rules:** 002 to 004, 007, and 008. `//:fault_handling_test` refuses common loops that wait and try again after an error.

## In a call to another service

**Bad:** it has no timeout, and a second source hides that the first one is down.

```go
answer, err := http.Get(registry)
if err != nil {
	answer, err = http.Get(mirror)
}
```

**Good:** `Call` adds the deadline, and later the breaker and the limit for this dependency (proposed). Use it for one try, and `Retry` for more.

```go
return faults.Call(ctx, faults.Options{
	Operation: "vmimage.resolve", Subject: registry, Limit: time.Minute, Tries: 1,
	Fault: faults.ImageRegistryUnreachable, Reporter: reporter,
}, fetch)
```

**Rules:** 019, 021, and 022. A lint rule refuses calls without a context. Only a reviewer sees the fallback.

## When new work starts

**Bad:** nobody asked if this computer may start work now.

```go
return provider.Launch(ctx, spec)
```

**Good:** `Launch` needs a permit. Only the fault manager gives one.

```go
permit, err := manager.Ask(ctx, faults.CreateWorkload, computer)
if err != nil {
	return err // Names the fault.
}

return provider.Launch(ctx, permit, spec)
```

In the [permit design](responses.md#restrictions), the bad one doesn't compile.

## When something waits

**Bad:** it may wait forever, and nobody can see what for.

```go
<-guest.Ready()
```

**Good:** `WaitFor` has a limit, the fault if the limit passes, and a fixed text that says what it waits for.

```go
return faults.WaitFor(ctx, faults.GuestBootFails, subject, limit, "the guest's first answer", guest.Ready())
```

**Rule:** 024. A lint rule refuses other waits. Only a reviewer sees if the text says enough.

## In a worker

**Bad:** the folder may hold someone's work, and the code drops the real error.

```go
if err := prepare(ctx, folder); err != nil {
	return os.RemoveAll(folder)
}
```

**Good:** the files stay, and the error has the name of the fault.

```go
if err := prepare(ctx, folder); err != nil {
	return faults.Wrap(faults.WorkspaceTemplateDamaged, subject, err)
}
```

**Rules:** 001 and 011. The shared test looks for a marker file after each response. Only a reviewer sees whose files a path holds.

## In a workload supervisor

**Bad:** running work ends after one missed answer, and nobody learns why.

```go
if guest.Ping(ctx) != nil {
	machine.Stop()
}
```

**Good:** `exec` waits for a limited time, and then returns an error with the name of the fault. The workload goes on, because [silence alone doesn't end it](../../faults/guest-stops-answering.md).

```go
err := faults.Retry(ctx, faults.Options{
	Operation: "guest.ping", Subject: subject, Limit: time.Minute, Tries: 3,
	Again: []faults.Fault{faults.GuestStopsAnswering}, Fault: faults.GuestStopsAnswering, Reporter: reporter,
}, guest.Ping)
if err != nil {
	return err // Names the fault.
}

return guest.Exec(ctx, command)
```

**Rules:** 002, 003, 007, and 012. The bad one doesn't compile, because `Stop` needs a fault with a reason for it in the catalog.

## In a workflow

**Bad:** without a retry policy, Temporal tries forever.

```go
ctx = workflow.WithStartToCloseTimeout(ctx, attempt)
err := workflow.ExecuteActivity(ctx, "CreateWorkload", spec).Get(ctx, nil)
```

**Good:** the shared function needs both limits, and the fault that a timeout stands for.

```go
err := faults.Activity{
	Tries: 3, Limit: time.Hour, OnTimeout: faults.GuestBootFails,
}.Run(ctx, "CreateWorkload", spec)
```

**Rules:** 003 and 018. A lint rule refuses `workflow.ExecuteActivity` outside the shared code. The `workflowcheck` tool from Temporal, which runs already, finds workflow code that isn't repeatable.

## In an activity

**Bad:** with three tries from Temporal, this one starts 15 machines.

```go
for range 5 {
	if err = provider.Launch(ctx, permit, spec); err == nil {
		return nil
	}
}

return err
```

**Good:** it tries once, and names the fault. `Wrap` returns no error if there wasn't one.

```go
err := provider.Launch(ctx, permit, spec)

return faults.Wrap(faults.GuestBootFails, subject, err)
```

**Rules:** 001, 005, and 006. `Retry` refuses to run inside an activity, and a shared test runs each activity twice. Only a reviewer finds a loop without a wait, as here.

## In a detector

**Bad:** if it can't read the disk, the result is the same as for a good disk. It also changes something.

```go
free, err := freeSpace(folder)
if err != nil {
	return nil, nil
}

if free < limit {
	cleanUp(folder)
}
```

**Good:** an error means unknown, and what comes next is up to the runner.

```go
free, err := freeSpace(folder)
if err != nil {
	return nil, err
}

status := faults.Absent
if free < limit {
	status = faults.Present
}

return []faults.Result{{Subject: computer, Status: status}}, nil
```

The [detector contract](detectors.md#the-contract) keeps the check read-only. A shared test takes the data away from each detector and expects `Unknown`, as `fault-handling-016` requires.

## From an error to a result

**Bad:** the caller gets a state and no error, so nobody can report the fault anymore.

```go
value, err := store.Load(ctx, id)
if err != nil {
	return View{State: Unavailable}, nil
}
```

**Good:** `Call` reports the fault that `load` names. After that, a state is enough.

```go
err := faults.Call(ctx, faults.Options{
	Operation: "secret.load", Subject: subject, Limit: time.Minute, Tries: 1,
	Reporter: reporter,
}, load)
if fault, known := faults.Of(err); known {
	return View{State: Unavailable, Reason: fault.String()}, nil
}

return view, errors.Join(err) // Any other error stays one.
```

**Rule:** 002. Only a reviewer sees that a result hides a fault.

## In the supervisor, from a workload

**Bad:** the workload chooses the fault and its owner.

```go
reporter.Report(ctx, message.Report)
```

**Good:** the supervisor knows who owns the connection, and accepts only what a workload can know.

```go
if message.Kind == guest.DiskFull {
	return faults.Wrap(faults.SystemDiskFull, connection.Workload, errGuest)
}
```

**Rules:** 002 and 010. A lint rule refuses `Report` outside the shared code.

## In a command

**Bad:** it says what a library saw, and not what's wrong or what to do.

```text
error: rpc error: code = Unavailable desc = connection refused
```

**Good:** it has a code and a sentence. It also has the name of the fault.

```text
error: function-restricted: afakt isn't starting workloads on this Mac, because it may be short of memory. They start again when that's over. Details: mac-memory-short
```

**Rule:** 007. The command's tests compare the output with a file.

## In the web UI

**Bad:** the server is down, and the page says that there are no workloads.

```ts
const workloads = await fetchWorkloads().catch(() => [])
```

**Good:** the page shows the error, and doesn't guess.

```ts
const result = await fetchWorkloads()
if (!result.ok) return showError(result.error)
```

**Rule:** 016. A lint rule refuses a `catch` that returns an empty value.
