---
type: Fault
title: The Mac sleeps while workloads are running
description: Workloads stop during sleep and go on afterward, with clocks that are behind.
x-afakt-id: 01maff46vcezka9gqaq6qknx35
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
  can-cause: [guest-clock-wrong.md, guest-stops-answering.md, destination-unreachable.md, keychain-locked.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [supervise]
  - file: internal/adapter/supervisor/save.go
    names: [Watch]
---

# The Mac sleeps while workloads are running

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 1 | 4 | 4 | Assumed | No |

When the Mac sleeps, its workloads stop too. The supervisor stops with them, so neither end waits for the other.

## Effect

Commands take longer by the time of the sleep. After the Mac wakes, [the guest's clock is probably behind](guest-clock-wrong.md). If someone set the keychain to lock during sleep, [the server can't read secrets](keychain-locked.md). Once workloads have a network, servers may have [closed the open connections](destination-unreachable.md) meanwhile. Severity is 1, because a workload goes on by itself.

## Cause

Closing a laptop, or leaving the Mac idle. Laptops do this daily, so probability is 4.

Nobody has tried a workload of afakt with a real sleep. From reading the code, no time limit on the connection to the guest ends it, because the connection has none for silence. With simulated time, commands went on after a pause of 5 minutes before their start and during it. The exception is a guest that pauses for more than a minute right after it has started a command. `exec` loses the output then, and says so.

## Prevention

None.

## Detection

In most cases, there's no message. Someone notices only that a command took longer, or that the time in the workload is behind. In the exception under Cause, where the guest pauses after it starts the command and before it opens the command's streams, `exec` fails with `the connection to the guest was lost, and the command may still be running`.

## Handling

### What afakt does

Nothing.

### What to do

Nothing, for the workload itself. If the time in it matters, [compare the clocks](guest-clock-wrong.md#what-to-do).

### Not built yet

Nobody has decided whether the supervisor should notice the wake.
