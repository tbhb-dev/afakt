---
type: Fault
title: Someone leaves a workload running
description: Nobody uses a workload anymore, or its ID is lost, and it keeps its memory and disk.
x-afakt-id: 01maff46vbexhrhfshxan2pd9j
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-23T17:03:23Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  can-cause: [mac-memory-short.md, mac-disk-full.md]
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [Create, find]
---

# Someone leaves a workload running

| Area | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| Workloads | None | 1 | 2 | 2 | Read in code | No |

A workload runs until someone deletes it, and nobody may remember to.

## Effect

It uses memory until the Mac restarts, and disk space until someone deletes it. Severity is 1.

## Cause

A closed terminal, a script that ends before its cleanup, or an agent that doesn't clean up. The probability is a guess, because nobody has counted. A successful `run` without `--rm` keeps the workload alive even after its main process ends. This comes from reading the code.

## Prevention

The manual page says to keep the ID. `run` prints the ID before launch unless the caller requests `--rm`, which asks for automatic deletion.

## Detection

`list` shows each workload with its state and age, but only when someone runs it.

## Handling

### What afakt does

Nothing.

### What to do

Find the ID with `afakt workload list --local`, then run `delete`.

### Not built yet

The plan has `prune`, a limit on how long a workload lives, and a timeout for an idle one.
