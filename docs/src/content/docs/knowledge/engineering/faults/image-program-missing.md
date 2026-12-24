---
type: Fault
title: A program that create needs is missing
description: The Mac doesn't have a program that afakt needs to fetch an image.
x-afakt-id: 01maff46v6eqzaj8nxdv68ypy8
x-afakt-fault-status: retired
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/create-command.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [fetchImages]
---

# A program that create needs is missing

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Create command](../../../../../systems/create-command.yaml) | Fail | 2 | 4 | 8, critical | Read in code | No |

This fault is retired: `create` fetches its images itself, so it can't happen anymore. The rest of the page describes versions that ran a script with `oras` and `jq`.

## Effect

No workload starts until someone installs the program. Severity is 2.

## Cause

A Mac that never had them, or an update that removed one. Probability is 4 because it's certain on a new Mac.

## Prevention

None. The command's manual page lists both programs.

## Detection

`create` fails at once. Without `oras`, the error says that it couldn't resolve the image, and doesn't mention the program.

## Handling

### What afakt does

`create` fails.

### What to do

Install the program, then run `create` again.

### Not built yet

Nobody has decided whether afakt should fetch images without these programs, or whether the error should say which one is missing.
