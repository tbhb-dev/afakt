---
type: Fault
title: A Linux worker has no user manager
description: The supervisor of a workload stays in the worker's service, so a stop of the service ends the workload.
x-afakt-id: 01mb5nhyqpeca9e5bhh8781hqn
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T08:00:00Z"
x-afakt-fault-step: start
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/vmprovider/provider.go
    names: [spawn]
  - file: internal/modules/workloads/internal/adapters/vmprovider/osdrivers/scope_linux.go
    names: [leaveService]
---

# A Linux worker has no user manager

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | No |

On Linux, `afakt-worker-next` starts each supervisor in a [systemd scope of its own](../architecture/workloads/supervision.md#start), so that a stop of the worker's service leaves the workload running. That needs the user manager of the worker's account. Without one, the supervisor stays where the worker is. The released `afakt worker` doesn't start supervisors this way.

## Effect

The workload starts and runs, until the worker's service stops, restarts, or gets an update. Then systemd ends the supervisor with its virtual machine, and the next run of the worker reports the instance as `lost`. Severity is 4, because people lose running work.

## Cause

The worker runs as a system service of an account without lingering, in a container without systemd, or with an `XDG_RUNTIME_DIR` that has no bus. A systemd older than 253 refuses the scope's settings, which counts too. Probability is 2, a guess.

Reproduced on Linux with a stand-in virtual machine: a transient service ran a worker whose `XDG_RUNTIME_DIR` had no bus, and a stop of the service ended the supervisor.

## Prevention

Run the worker where its account has a user manager. For a worker that runs without anyone signed in, `loginctl enable-linger` keeps the manager running.

## Detection

The worker logs `the supervisor stays in this program's service, so a stop of the service will end its workload` at each boot, with the reason, such as `no systemd user manager`.

## Handling

### What afakt does

It starts the workload anyway and logs the warning.

### What to do

1. Read the reason in the worker's log.
2. Give the worker's account a user manager. Don't stop or restart the worker while a workload that you need runs: that ends it.
3. Start the workload again.

### Not built yet

Nobody has decided whether such a worker refuses instances instead.
