---
type: Fault
title: A workload fails to start
description: The virtual machine hangs, stops or takes too long while it's starting.
x-afakt-id: 01maff46vaefkrqhdjcg8nbaxt
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:25:38Z"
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
  - test: "internal/adapter/outbound/vmprovider/main_darwin_test.go#TestPrepareGivesReason"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stage_test.go#TestLaunchGivesReason"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [bootLimit]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [launchLimit, removeFiles, guestReason]
  - file: internal/adapter/outbound/vmprovider/prepare_darwin.go
    names: [refused]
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

`create` fails and `run` returns 125. If the guest says why it can't start the container, the error of both has that reason, after `container did not start`. If the guest stops during boot without a reason, both suggest two possible causes: the image, or the workspace disk. The real cause may be a different one.

## Handling

### What afakt does

It stops the virtual machine and deletes its folder and its log. The guest's console output isn't recorded, so without a reason from the guest nothing shows what went wrong.

A worker tries up to three times. If the supervisor ends by itself during the first try, afakt refuses the other two, because the first one marked the folder as someone's work. A test with a stand-in reproduced that.

### What to do

If the error has the guest's reason, fix that first, such as a program that the image lacks. Otherwise run the command again. If it keeps failing, close other programs first.

### Not built yet

Nobody has decided how to keep a failed boot's log, or how a worker's second try can work.
