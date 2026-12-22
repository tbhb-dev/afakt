---
type: Fault
title: A program that create needs is missing
description: The Mac doesn't have a program that afakt needs to fetch an image.
x-afakt-id: 01maff46v6eqzaj8nxdv68ypy8
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 4
x-afakt-fault-detection: 2
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/images.sh
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [fetchImages]
---

# A program that create needs is missing

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | Medium | 3 | 4 | 2 | Read in code | No |

`create` runs a script that needs `oras` and `jq`. afakt doesn't install them.

## Effect

No workload starts until someone installs the program. Severity is 3.

## Cause

A Mac that never had them, or an update that removed one. Occurrence is 4 because it's certain on a new Mac.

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
