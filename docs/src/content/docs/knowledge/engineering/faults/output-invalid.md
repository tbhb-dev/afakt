---
type: Fault
title: The output of a workload is missing or invalid
description: A workload ends without the output that its spec requires, or with results that the server refuses.
x-afakt-id: 01mb27cd47e7frhhxs08d4vnph
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: collect-output
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/app/workload/content/output.go
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# The output of a workload is missing or invalid

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Assumed | No |

A workload's [output](../architecture/workloads/input-output.md#output) is files, and small results in `results.json`. A workload can end without them, or with results that don't pass the checks.

## Effect

The output is `Failed`, and an agent launch fails with the same reason. Severity is 2, because the step or a repair step has to run again.

## Cause

- The spec requires output, and the folder or `results.json` is missing or empty.
- `results.json` is too large, has more fields than afakt takes, isn't a JSON object, or doesn't fit the schema.
- The files are larger than the disk, which holes in a file make possible.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. The design gives the output one of the reasons `OutputMissing`, `OutputInvalid`, or `OutputTooLarge`.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the server check `results.json` and record the reason. Another workload can still take a failed output as input, so that it can repair the files.
