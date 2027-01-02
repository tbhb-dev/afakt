---
type: Fault
title: The Mac runs short of memory
description: Running workloads need more memory than the Mac has, so everything on it slows down.
x-afakt-id: 01maff46v6fsa8dw6fymcwfcmp
x-afakt-fault-status: approved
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
  handled-by: [../../../../../systems/afakt.yaml]
  can-cause: [guest-stops-answering.md, guest-boot-fails.md, supervisor-crash.md]
x-afakt-code:
  - file: internal/app/workload/start.go
    names: [create]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [machine, defaultMemory]
---

# The Mac runs short of memory

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | None | 2 | 2 | 4 | Assumed | No |

Every workload can use up to 6 GiB of memory and 4 CPUs. `create`, `run`, and a [named worker](../../../manual/reference/commands/afakt/afakt-worker-start.1.md) start another one without counting those that already run. A worker runs only one of its own at a time. This comes from reading the code.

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

Close other programs that use a lot of memory first. If that isn't enough, look at your workloads with `afakt workload list --local`. A `running` one uses memory. One that's `exited` can still use some while its virtual machine passes on the rest of the output.

**Deleting a workload ends everything that runs in it and deletes its files, including `/workspace`.** You can't undo that, and the command doesn't ask first. If you need something from a running workload, [take it out](../../../manual/guides/workloads/take-work-out.md) first. From an `exited` one, [copy its disk](main-process-ends-first.md#what-to-do).

Then delete the workloads that you don't need, each with `afakt workload delete --local ID`.

### Not built yet

The plan has a detector for short memory. When it finds a shortage, afakt [refuses new workloads on that Mac](../architecture/fdir/responses.md#restrictions) until it's over. Running workloads go on. The plan also lets people [set a workload's memory](../architecture/workloads/spec/fields.md#fields-of-the-workload).
