---
type: Fault
title: The Mac runs short of memory
description: Running workloads need more memory than the Mac has, so everything on it slows down.
x-afakt-id: 01maff46v6fsa8dw6fymcwfcmp
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: computer-affected
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [guest-stops-answering.md, guest-boot-fails.md, supervisor-crash.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [machine, defaultMemory]
---

# The Mac runs short of memory

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 2 | 2 | 4 | Assumed | No |

Every workload can use up to 6 GiB of memory and 4 CPUs. `create` and `run` start another one without counting those that already run. The run path comes from reading the code.

## Effect

Every workload and program on the Mac slows down. Severity is 2. It can lead to worse, because a [guest can stop answering](guest-stops-answering.md). Nobody has tested either.

## Cause

More workloads than the Mac has memory for, or other programs that need a lot of memory. The probability is a guess, because nobody has counted.

## Prevention

None.

## Detection

None from afakt. Someone notices that the Mac is slow. macOS can show a window that says `Your system has run out of application memory`.

## Handling

### What afakt does

Nothing.

### What to do

Delete some workloads.

### Not built yet

Nobody has decided whether `create` should refuse when memory is short, or what a workload's default size should be.
