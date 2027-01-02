---
type: Fault
title: A worker can't start a supervisor outside its service
description: A worker that can't keep a workload past its own stop refuses it before getting images.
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
  - test: "internal/modules/workloads/internal/adapters/vmprovider/osdrivers/scope_linux_test.go#TestPrepareRefusesWithoutScope"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/vmprovider/osdrivers/host_windows_test.go#TestLeaveServiceNeedsABreakaway"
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
  - file: internal/modules/workloads/internal/adapters/vmprovider/osdrivers/scope_windows.go
    names: [LeaveService]
  - file: internal/modules/workloads/internal/app/claim_take.go
    names: [refuse]
---

# A worker can't start a supervisor outside its service

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

On Linux, `afakt-worker-next` starts each supervisor in a [systemd scope of its own](../architecture/workloads/supervision.md#start), so that a stop of the worker's service leaves the workload running. That needs the user manager of the worker's account. The released `afakt worker` doesn't start supervisors this way.

On Windows, `afakt-worker-next` starts the supervisor outside the worker's job object so the workload keeps running when the job ends.

## Effect

The worker takes no workload from the server. The server keeps the workload waiting and tries again, after a minute at first and then up to every 10 minutes, so another worker can take it. Severity is 2, because a person has to change the computer first.

## Cause

The worker runs as a system service of an account without lingering, in a container without systemd, or with an `XDG_RUNTIME_DIR` that has no bus. A systemd older than 253 refuses the scope's settings, which counts too. Probability is 2, a guess.

Reproduced only with stand-ins for `systemd-run` and the virtual machine. Nobody has tried the refusal with a server and a worker that has no user manager.

On Windows, the worker runs inside a job object that forbids breakaway.

## Prevention

Run the worker as a systemd user service, with linger on: `loginctl enable-linger` keeps the user manager running after you log out.

On Windows, start the worker outside a job that forbids breakaway.

## Detection

A Linux worker reports the missing scope.

```text
warning: worker NAME didn't take the workload: preparation-failed: no scope from a systemd user manager: run the worker as a systemd user service, with linger on. The server tries again.
```

For Windows workers, the warning points to the job object.

```text
warning: worker NAME didn't take the workload: preparation-failed: the worker's job object allows no breakaway, so a workload would end with it: start the worker from outside that job. The server tries again.
```

Look for `the worker doesn't take an instance` in the worker's log. On Linux, that entry includes the output from `systemd-run`.

If the user manager stops between claim and start, the instance ends with `boot-failed` (see `instance not booted` in the worker's log).

## Handling

### What afakt does

It tries to make a scope before it gets the images, and refuses the instance if it can't. It tries again right before it starts the supervisor, and starts none without a scope.

A Windows worker checks for breakaway before getting images. It refuses a restrictive job before it creates an instance folder or starts a supervisor.

The check reads only the worker's immediate job object, so an outer job that forbids breakaway can still keep the supervisor in that job (tbhb-dev/afakt#3614).

### What to do

1. Read what `systemd-run` said in the worker's log.
2. Run the worker as a systemd user service, and turn linger on.
3. Wait for the server's next try.

On Windows, start the worker from outside the restrictive job and wait for the server's next try.

### Not built yet

An instance that ends as `boot-failed`, because the user manager stopped after the worker had taken the workload, doesn't give whoever waits that reason.
