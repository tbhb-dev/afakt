---
type: Fault
title: The image registry doesn't answer
description: A new workload needs the registry, even if its image is already on the Mac.
x-afakt-id: 01maff46vafx3rfw6vpayme9wk
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 2
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/images.sh
---

# The image registry doesn't answer

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | Medium | 3 | 3 | 2 | Read in code | No |

`create` asks `ghcr.io` which image is the latest before it looks at its own copy. If the registry doesn't answer, it stops there.

## Effect

No new workload starts, though the image may already be on the Mac. Running workloads aren't affected. Severity is 3.

## Cause

No network, or a registry outage. The occurrence score is a guess, because nobody has counted.

## Prevention

None. The command's manual page says that it needs network access each time.

## Detection

`create` fails and names the image it couldn't resolve.

## Handling

### What afakt does

`create` fails. It doesn't try again or use the saved image.

### What to do

Wait for the network, then run `create` again.

### Not built yet

Nobody has decided whether `create` should use the saved image when the registry is away.
