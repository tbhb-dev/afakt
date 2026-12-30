---
type: Fault
title: The boot of a claimed start fails
description: A named worker claims a start of a workload from the server, and its virtual machine doesn't come up.
x-afakt-id: 01mb2vzemwfzwabpm93zznnezm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T07:45:00Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/disks_test.go#TestBootFailsBeforeMarker"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/disks_test.go#TestBootOrders"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/managedboot.go
    names: [bootOnce, bootFailed]
---

# The boot of a claimed start fails

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

A named worker claims a start of a [workload from the server](../../../manual/reference/commands/afakt/afakt-workload.1.md#workloads-from-the-server), and the virtual machine doesn't come up. The worker doesn't tell a passing cause from a lasting one. Nobody can create such a workload yet.

## Effect

The start ends as `failed` before its command could run. Severity is 2 because the work has to start again.

## Cause

A hypervisor that can't start, a guest that doesn't sign in, an image that the cache has lost, or a busy computer. A worker that crashes during the boot has the same effect. Probability is 2, a guess.

## Prevention

The worker fetches the images before it claims.

## Detection

The worker's log has `start not booted`, with the start, and the error. The server shows the reason of the end: `boot-failed`, `image-not-ready`, or `not-started` after a crash of the worker.

```text
start not booted
```

## Handling

### What afakt does

It writes a record of the attempt into the workload's folder before it boots, and never boots that start a second time. A failure before the command could run ends the start with its reason, and the worker reports the end once the virtual machine has gone. The files stay.

### What to do

1. Read the supervisor's log in the worker's folder for logs.
2. Fix the cause, and create the work again.

### Not built yet

A second and a third try, with a new virtual machine and fresh disks, for a failure before the command ran. The requirement [`second-start`](../../../../../requirements/worker/second-start.yaml) asks for them, and afakt doesn't meet it.
