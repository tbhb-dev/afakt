---
type: Fault
title: A Linux worker has no user manager
description: A Linux worker can't keep a workload past its own stop, so it refuses the workload.
x-afakt-id: 01mb5nhyqpeca9e5bhh8781hqn
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T08:00:00Z"
x-afakt-fault-step: prepare
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/adapters/vmprovider/launch_internal_test.go#TestRefusalWithoutAScope"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/vmprovider/osdrivers/scope_linux_test.go#TestLeaveServiceWithoutUserManager"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/vmprovider/local/managed_test.go#TestPrepareRefusesWithoutScope"
    shows: stand-in
  - test: "internal/modules/workloads/internal/app/claim_loop_internal_test.go#TestWorkerRefusesFailedPreparation"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/vmprovider/provider.go
    names: [CheckScope, leaveService, spawn]
  - file: internal/modules/workloads/internal/adapters/vmprovider/osdrivers/scope_linux.go
    names: [LeaveService]
  - file: internal/modules/workloads/internal/app/claim_take.go
    names: [refuse]
---

# A Linux worker has no user manager

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

On Linux, `afakt-worker-next` starts each supervisor in a [systemd scope of its own](../architecture/workloads/supervision.md#start), so that a stop of the worker's service leaves the workload running. That needs the user manager of the worker's account. The released `afakt worker` doesn't start supervisors this way.

## Effect

The worker takes no workload from the server. The server keeps the workload waiting and tries again, after a minute at first and then up to every 10 minutes, so another worker can take it. Severity is 2, because a person has to change the computer first.

## Cause

The worker runs as a system service of an account without lingering, in a container without systemd, or with an `XDG_RUNTIME_DIR` that has no bus. A systemd older than 253 refuses the scope's settings, which counts too. Probability is 2, a guess.

Reproduced only with stand-ins for `systemd-run` and the virtual machine. Nobody has tried the refusal with a server and a worker that has no user manager.

## Prevention

Run the worker as a systemd user service, with linger on: `loginctl enable-linger` keeps the user manager running after you log out.

## Detection

Whoever waits for the workload gets this warning:

```text
warning: worker NAME didn't take the workload: preparation-failed: no scope from a systemd user manager: run the worker as a systemd user service, with linger on. The server tries again.
```

The worker logs `the worker doesn't take an instance`, with what `systemd-run` said.

If the user manager stops after the worker has taken the workload, the start fails instead. The instance ends with the reason `boot-failed`. The worker's log says why, under `instance not booted`.

## Handling

### What afakt does

It tries to make a scope before it gets the images, and refuses the instance if it can't. It tries again right before it starts the supervisor, and starts none without a scope.

### What to do

1. Read what `systemd-run` said in the worker's log.
2. Run the worker as a systemd user service, and turn linger on.
3. Wait for the server's next try.

### Not built yet

An instance that ends as `boot-failed`, because the user manager stopped after the worker had taken the workload, doesn't give whoever waits that reason.
