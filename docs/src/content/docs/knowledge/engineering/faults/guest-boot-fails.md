---
type: Fault
title: A workload fails to start
description: The virtual machine hangs, stops or takes too long while it's starting.
x-afakt-id: 01maff46vaefkrqhdjcg8nbaxt
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: boot
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 2
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: medium
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/vz_darwin_test.go#TestAcceptGuestTimeout"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [bootLimit]
  - file: internal/adapter/outbound/vmprovider/provider_darwin.go
    names: [launchLimit, release]
---

# A workload fails to start

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | Medium | 3 | 3 | 2 | Read in code | Stand in |

The guest has 60 seconds to connect to its supervisor, and `create` waits 90 seconds in all. A guest that ends or needs longer than that doesn't become a workload.

## Effect

The workload doesn't start. Severity is 3, and there's no work to lose because nobody has used the workload yet.

## Cause

A busy Mac, an image that lacks a program, or a guest that hangs while starting. Nobody has measured a busy Mac, so occurrence is a guess.

## Prevention

None.

## Detection

`create` fails and suggests two possible causes: the image, or the workspace disk. The real cause may be a different one.

## Handling

### What afakt does

It stops the virtual machine and deletes its folder, including the log. The guest's console output isn't recorded, so nothing shows what went wrong.

A worker tries up to three times. If the supervisor ends by itself during the first try, afakt refuses the other two, because the first one marked the folder as someone's work. A test with a stand-in reproduced that.

### What to do

Run `create` again. If it keeps failing, close other programs first.

### Not built yet

Nobody has decided how to keep a failed boot's log, or how a worker's second try can work.
