---
type: Fault
title: A workload fails to start
description: The virtual machine hangs, stops or takes too long while it's starting.
x-afakt-id: 01maff46vaefkrqhdjcg8nbaxt
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T15:03:32Z"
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
  - test: "internal/adapter/outbound/vmprovider/vz_darwin_test.go#TestBootFailure"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/main_darwin_test.go#TestPrepareGivesReason"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stage_test.go#TestLaunchGivesReason"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedStartKeepsLog"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedStartsKeepFewLogs"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestSlowStartKeepsLog"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [bootLimit, Serve, bootFailure]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [launchLimit, removeFiles, endReason]
  - file: internal/adapter/outbound/vmprovider/prepare_darwin.go
    names: [refused]
  - file: internal/adapter/outbound/vmprovider/launch.go
    names: [failed, keepLog]
---

# A workload fails to start

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

The guest has 60 seconds to connect to its supervisor, and `create` and `run` wait 90 seconds for the supervisor after the fetch. A guest that ends or needs longer than that doesn't become a workload.

## Effect

The workload doesn't start. Severity is 2 because the workload needs to start again. `run` holds the main process behind a gate until the workspace is ready.

## Cause

A busy Mac, an image that lacks a program, [a damaged image disk](image-disk-damaged.md), or a guest that hangs while starting. Nobody has measured a busy Mac, so probability is a guess. Stand-in tests exercise the guest connection timeout, and a test supplies a failed launch to `run` and checks the returned status.

## Prevention

None.

## Detection

`create` fails and `run` returns 125. The error of both has the supervisor's reason, after `the workload ended`, and then the path of the supervisor's log:

| Reason | What happened |
| --- | --- |
| `container did not start`, and the guest's own reason | The guest refused the container. The image may lack a folder |
| `the VM ended by itself` | The guest switched the virtual machine off |
| `the VM failed` | macOS reported an error, as it does when something kills the virtual machine's process |
| `the guest didn't connect within 1m0s` | The guest hangs while it starts. A guest whose kernel panics looks the same, because its virtual machine keeps running |
| `the guest closed its connection` | The guest connected, and closed the connection before the workload was ready |
| Another text | The supervisor couldn't start the virtual machine. It may lack the right to do so |

If something kills the supervisor, nobody can write a reason. The error then says `stopped while booting` and suggests two possible causes: the image, or the workspace disk.

## Handling

### What afakt does

It stops the virtual machine and deletes its folder. It saves the supervisor's log as `ID.failed.log` in the folder for logs, and keeps the last 5 of these. If files of the folder stay, the error says which command deletes them. The guest's console output isn't recorded, so if the guest hangs, the log may not say why. A Ctrl-C deletes the log too.

A worker tries up to three times. If the supervisor ends by itself during the first try, afakt refuses the other two, because the first one marked the folder as someone's work. A test with a stand-in reproduced that.

### What to do

If the error has the guest's reason, fix that first, such as a program that the image lacks. Otherwise read the log at the path in the error, and run the command again if that doesn't explain the failure. If it keeps failing, close other programs first.

### Not built yet

Nobody has decided how to record the guest's console, or how a worker's second try can work.
