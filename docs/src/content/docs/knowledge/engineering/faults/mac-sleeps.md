---
type: Fault
title: The Mac sleeps while workloads are running
description: Workloads pause during sleep, their clocks can be late afterward, and a remote worker can lose its agent launch.
x-afakt-id: 01maff46vcezka9gqaq6qknx35
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: recover
x-afakt-fault-severity: 4
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 16
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/supervisor/guesttest/save_test.go#TestWatchSyncsClockAfterSleep"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/commands_test.go#TestPausedGuest"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
  can-cause: [guest-clock-wrong.md, guest-stops-answering.md, destination-unreachable.md, keychain-locked.md, remote-worker-unavailable.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [supervise]
  - file: internal/adapter/supervisor/save.go
    names: [Watch]
  - file: internal/workflow/agent.go
    names: [AgentLauncher, RunAgent]
---

# The Mac sleeps while workloads are running

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Recover | 4 | 4 | 16, critical | Read in code | Stand in |

When the Mac sleeps, its workloads stop too. The supervisor stops with them, so neither end waits for the other.

## Effect

Temporal gives up an agent launch if the worker's Mac sleeps for about a minute or more, and Temporal itself runs on another computer that stays awake. Severity is 4, because people lose the agent's work. Someone has to repeat the run and its model requests.

Other commands only take longer by the time of the sleep. The [guest's clock may lag](guest-clock-wrong.md) until the supervisor can send a correction. If someone set the keychain to lock during sleep, [the server can't read secrets](keychain-locked.md). Servers may have [closed open connections](destination-unreachable.md) meanwhile.

## Cause

Closing a laptop, or leaving the Mac idle. Laptops do this daily, so probability is 4.

Nobody has tried a workload of afakt with a real sleep. This comes from reading the code:

- **The connection to the guest** has no time limit for silence, so a sleep doesn't end it. In a test with simulated time, commands went on after a pause of 5 minutes before their start and during it.
- **An agent launch** fails after a minute without a heartbeat [from its worker](remote-worker-unavailable.md), and a sleeping worker sends none. If Temporal runs on the same Mac, it sleeps too. Nobody knows whether the launch goes on after that.

## Prevention

None.

## Detection

If Temporal runs on another computer, a read of an agent launch's result answers `running` while the worker's Mac sleeps. After a sleep of about a minute or more that ends before the launch's workflow does, an hour, its time limit, and 2 minutes after the submission, a run that had started has the outcome `lost`, with the reason `heartbeat-timeout-workload-may-still-run`. After a longer one, expect `timed-out`, with the reason `execution-timeout-workload-may-still-run`, or `activity-not-started` if the worker hadn't taken the launch yet.

For other workloads, there's no message in most cases. A person notices only that a command took longer, or that the time in the workload is behind until the correction. If [the guest doesn't answer](guest-stops-answering.md) after the Mac wakes, a new `exec` waits for up to 60 seconds, and then fails without having started its command. An `exec` whose command the guest has already accepted fails with `the connection to the guest was lost, and the command may still be running` when the guest takes more than a minute to open its streams.

## Handling

### What afakt does

After each health answer from the guest, the supervisor checks whether the host's wall clock has gained or lost at least one second relative to its monotonic clock since the last sync. If so, it sends the time. It waits five seconds between checks, and longer after silence. In the stand-in test, it corrects the clock after a simulated sleep even if the guest misses a check.

Temporal doesn't try a lost launch again. After the Mac wakes, the worker ends the run and tries to remove its workload.

### What to do

For a workload that you started yourself, nothing. If the time in it matters, [compare the clocks](guest-clock-wrong.md#what-to-do).

After an agent launch, [read its result](../../../manual/reference/commands/afakt/afakt-server-start.1.md#read-the-result-of-a-launch). If it's `lost` or `timed-out`:

1. Unless the reason is `activity-not-started`, check the worker for [a workload left running](workload-left-running.md#what-to-do). You can't undo deleting it, and its files go too.
2. Send the request again if you still want the work. That can be a second run of the same work.

### Not built yet

The plan is that a silent worker doesn't end a launch anymore. After a minute, the launch [shows as unreachable](../architecture/workloads/scheduling.md#failures), and it goes on when the Mac wakes up. Only a person ends it earlier. Nobody has decided whether afakt should keep the Mac awake during a launch.
