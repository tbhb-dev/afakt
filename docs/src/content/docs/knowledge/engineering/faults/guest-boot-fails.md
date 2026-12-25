---
type: Fault
title: A workload fails to start
description: The virtual machine hangs, stops or takes too long while it's starting.
x-afakt-id: 01maff46vaefkrqhdjcg8nbaxt
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:07:00Z"
x-afakt-fault-step: boot
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/vz_darwin_test.go#TestAcceptGuestTimeout"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/supervise_darwin_test.go#TestStopDuringBoot"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/lost_test.go#TestUnasked"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/main_darwin_test.go#TestPrepareGivesReason"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/main_darwin_test.go#TestLateClock"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/owner_test.go#TestSyncClock"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stage_test.go#TestLaunchGivesReason"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stage_test.go#TestLateSupervisorFindsBootFiles"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedStartKeepsLog"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedStartsKeepFewLogs"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestSlowStartKeepsLog"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestFailedSignIn"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestFailedContainer"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestRefusedCertificates"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [bootLimit, Serve, see]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [launchLimit, removeFiles, unasked, endReason]
  - file: internal/adapter/outbound/vmprovider/prepare_darwin.go
    names: [prepare, refused, waitForJob]
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [syncClock, ownWorkspace]
  - file: internal/guest/rpc/session.go
    names: [operationTimeout]
  - file: internal/adapter/supervisor/guest.go
    names: [signInLimit, containerLimit, attempted]
  - file: internal/adapter/outbound/vmprovider/launch.go
    names: [failed, keepLog]
---

# A workload fails to start

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

The guest has 60 seconds to connect to its supervisor, and `create` and `run` wait 90 seconds for the supervisor after the fetch. A guest that ends or needs longer than that doesn't become a workload. After it has connected, it has 20 seconds to set its clock, and then a minute to get the image ready.

## Effect

The workload doesn't start. Severity is 2 because the workload needs to start again. `run` holds the main process behind a gate until the workspace is ready.

## Cause

A busy Mac, an image that lacks a program, [a damaged image disk](image-disk-damaged.md), or a guest that hangs while starting. Probability is a guess, because nobody has measured a busy Mac. Stand-in tests exercise the guest connection timeout, and a test supplies a failed launch to `run` and checks the returned status.

A guest can also be late with its clock. If it needs a second or longer, the supervisor sends the newer time once, and the guest has another 20 seconds for that. A stand-in that took 1.5 seconds still started. It's rare for a guest to be this late. Real guests took 1 to 3 milliseconds, on a Mac that was busy with other programs.

## Prevention

A launch that fails, such as during the fetch, frees the lock on the workload's folder at once. The next launch then starts its own supervisor, even if that one is late.

## Detection

`create` fails and `run` returns 125. The error of both has the supervisor's reason, after `the workload ended`, and then the path of the supervisor's log:

| Reason | What happened |
| --- | --- |
| `container did not start`, and the guest's own reason | The guest refused the container. The image may lack a folder |
| `container did not start`, without a reason | None of 100 tries to run a first command in the container worked |
| `the VM ended by itself` | The guest switched the virtual machine off |
| `the VM failed` | macOS reported an error, as it does when something kills the virtual machine's process |
| `the guest didn't connect within 1m0s` | The guest hangs while it starts. A guest whose kernel panics looks the same, because its virtual machine keeps running |
| `the guest closed its connection` | The guest connected, and closed the connection before the workload was ready |
| `read length: i/o deadline reached` | The guest connected, and then didn't set its clock within 20 seconds, or didn't get the image ready within a minute. It's the image if the log has two lines that start with `SyncClock`, or one with less than a second. The computer is probably busy, or paused the guest |
| `workspace owner was not set`, with `the output stream ended early` and the text of the line before | The container started, and then the guest needed more than a minute to give `/workspace` to its user |
| Another text | The supervisor couldn't start the virtual machine. It may lack the right to do so |

If something kills the supervisor, nobody can write a reason. The error then says `stopped while booting` and suggests two possible causes: the image, or the workspace disk.

## Handling

### What afakt does

It stops the virtual machine and deletes its folder. It saves the supervisor's log as `ID.failed.log` in the folder for logs, and keeps the last 5 of these. If files of the folder stay, the error says which command deletes them. The guest's console output isn't recorded, so if the guest hangs, the log may not say why. A Ctrl-C deletes the log too.

What if someone stops a workload while it boots? Once the guest has connected, the boot gets 2 seconds to finish, so that the guest can save its disks. Without a save, the caller hears that the stop is unsaved, and the disks stay.

A worker tries up to three times. If the supervisor ends by itself during the first try, afakt refuses the other two, because the first one marked the folder as someone's work. A test with a stand-in reproduced that.

The [new kind of connection](guest-connection-breaks.md), which no command uses yet, starts with a sign-in. Its limits and reasons are different.

- **For the sign-in,** the guest has a minute, and tries again every 100 milliseconds. A lost or late attempt doesn't stop the next one. But the first refused certificate or broken rule ends the start.
- **For the clock and the container,** it has 20 seconds together. If it's late with the clock, the supervisor sends the newer time. If time runs out while the main process starts, that process may have done some of its work already.

| Reason | What happened |
| --- | --- |
| `no sign-in from the guest within a minute` | The guest never finished a sign-in. The error has the reason of the last attempt |
| `the guest and its supervisor refused each other's certificates` | The guest's certificates are from another boot, or its program doesn't belong to this afakt. A wrong clock [isn't the reason](guest-clock-wrong.md) |
| `the VM ended before its guest signed in` | The guest switched the virtual machine off, or something ended it |
| `the guest's clock isn't set`, or `container did not start` | The guest signed in, and then failed, took too long, or lost its connection |

### What to do

If the error has the guest's reason, fix that first, such as a program that the image lacks. Otherwise read the log at the path in the error, and run the command again if that doesn't explain the failure. If it keeps failing, close other programs first.

### Not built yet

Nobody has decided how to record the guest's console, or how a worker's second try can work.
