---
type: Fault
title: A workload's supervisor stops answering
description: The supervisor process is still there but doesn't respond, so commands for its workload wait.
x-afakt-id: 01mag18ve9fr484hqfdxk24c57
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: attach
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: medium
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/stop_darwin_test.go#TestStopFallback"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider_darwin.go
    names: [stop, connect]
  - file: internal/adapter/outbound/vmprovider/stop_darwin.go
    names: [end, Discard]
---

# A workload's supervisor stops answering

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Ignore | Medium | 3 | 3 | 5 | Read in code | Stand in |

`exec`, `shell`, and `delete` connect to a workload through its supervisor. If that process hangs, the workload may still run, but nobody can get to it.

## Effect

`exec` and `shell` don't work for that workload. For a worker's workload whose create failed, the virtual machine also keeps its memory, and its record stays `releasing`. Severity is 3 because work stops and needs a person.

## Cause

A bug in the supervisor or the hypervisor library, or someone pausing the process. Nobody has seen it, so occurrence is a guess. That `exec` has no time limit here comes from reading the code. Tests with stand-ins reproduced the failed cleanup and the forced stop.

## Prevention

None.

## Detection

None. The command doesn't end, and doesn't print anything. For a worker's workload, the server logs `destroy failed: cleanup will retry`.

## Handling

### What afakt does

`exec` waits without a limit. `delete` works: after a short wait, it ends the supervisor by force. The cleanup of a worker's failed create doesn't use force, so it tries again without end.

### What to do

Press Ctrl-C and run `delete`. For a worker's workload, end its `afakt-workload` process by hand.

### Not built yet

The plan has a time limit for `exec`. Nobody has decided whether a worker's cleanup should use force.
