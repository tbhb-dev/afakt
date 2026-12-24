---
type: Fault
title: The image registry doesn't answer
description: A new workload needs the registry, even if its image is already on the Mac.
x-afakt-id: 01maff46vafx3rfw6vpayme9wk
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmimage/fetch_test.go#TestFetchCore"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmimage/fetch.go
    names: [resolve]
---

# The image registry doesn't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

`create` and `run` ask `ghcr.io` which image is the latest before it looks at its own copy. If the registry doesn't answer, it stops there.

## Effect

No new workload starts, though the image may already be on the Mac. Running workloads aren't affected. Severity is 2.

## Cause

No network, or a registry outage. The probability is a guess, because nobody has counted.

## Prevention

None. The command's manual page says that it needs network access each time.

## Detection

`create` fails, names the image it couldn't resolve, and says why. `run` returns 125. The original run change reproduced a dead proxy. The current command-line test uses a stand-in image error. If afakt resolved the image before, the error also says that `afakt` doesn't work offline yet.

## Handling

### What afakt does

`create` fails. It doesn't use the saved image.

### What to do

Wait for the network, then run the command again.

### Not built yet

Nobody has decided whether `create` should use the saved image when the registry is away.
