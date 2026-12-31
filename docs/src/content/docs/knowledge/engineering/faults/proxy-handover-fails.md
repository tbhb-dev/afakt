---
type: Fault
title: The guest's connection doesn't get to the workload proxy
description: The supervisor accepts the guest's connection, but can't hand it over to the workload proxy.
x-afakt-id: 01mb3hdt15f0xr07jhgd1y2pzp
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T13:00:45Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/adapters/supervisor/boot_internal_test.go#TestSuperviseWithoutAWorkingProxy"
    shows: stand-in
  - test: "internal/modules/workloads/afaktworkloadproxy/module_internal_test.go#TestShieldsBeforeTheHandover"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/supervisor/proxy.go
    names: [startProxy, launchProxy, run]
  - file: internal/modules/workloads/internal/adapters/supervisor/supervisor.go
    names: [connect, noSignIn, signedIn]
  - file: internal/modules/workloads/internal/adapters/supervisor/port.go
    names: [accept, pass]
  - file: internal/modules/workloads/afaktworkloadproxy/module.go
    names: [New]
  - file: internal/modules/workloads/afaktworkloadproxy/signin.go
    names: [signIn]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# The guest's connection doesn't get to the workload proxy

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

The workload proxy reads the guest's connection, and gets it from the supervisor in [a handover](../../rfcs/0019-workload-trust-boundary/processes.md#sockets-that-the-supervisor-passes-on).

## Effect

The guest can't sign in, and the start of the workload fails. Nobody loses work, because the container hasn't started. Severity is 2.

## Cause

The system refuses to pass the socket on, such as at its limit of open files. Or the proxy ends before it has the connection. Windows has two more causes:

- **Windows Error Reporting refuses its setting.** The supervisor and the proxy each set it before they read credentials, and neither reads them without it.
- **The job object of the proxy fails.** Windows can't set it up, or refuses to put the proxy in it. The supervisor then doesn't send the handover.

The probability is a guess.

## Prevention

None.

## Detection

The start fails. The error has `pass the guest's socket to the workload proxy` if the system refused the socket, and `the workload proxy did not report the guest's sign-in` if the proxy ended or the guest didn't sign in. After a minute without a sign-in, it starts with this:

```text
no guest signed in within a minute
```

On Windows, the error can also have `limit the workload proxy`, or `give the proxy the` and the name of a pipe. A supervisor that can't set error reporting says `disable core dumps before reading credentials`. If only the proxy can't, the supervisor's log has `keep the handover out of crash reports`.

A connection whose handshake doesn't complete doesn't fail the start by itself. The supervisor keeps the port open and passes each new connection on until the guest has signed in. A completed handshake makes its connection the only one of the boot.

## Handling

### What afakt does

The supervisor ends the proxy and the virtual machine, and the start fails with the step's error. It never reads the guest's connection itself.

### What to do

Read the supervisor's log, which has the proxy's own lines, and start the workload again. If it fails again, report the reason.

### Not built yet

Only the new module tree starts a proxy. Today's `afakt-workload` reads the guest's connection itself.
