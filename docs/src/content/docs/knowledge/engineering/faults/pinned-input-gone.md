---
type: Fault
title: A pinned input is no longer there
description: A spec has the digest of an input whose image afakt has deleted.
x-afakt-id: 01mb27cd71f7sbb9zgda06kvg9
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: create
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/app/workload/content/input.go
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# A pinned input is no longer there

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Assumed | No |

A caller can give an [input](../architecture/workloads/input-output.md#input) as the digest of an earlier output. afakt [deletes such an image by age](../architecture/workloads/storage.md#deletion-by-age), so a later caller may not find it.

## Effect

The new workload can't start. Severity is 2, because a person has to give another input or run the earlier step again.

## Cause

Nobody used the image as input for its retention time, and no unfinished workload had it as input. The probability is a guess.

## Prevention

afakt never deletes an image while an unfinished workload has it as input. It also keeps each version of an agent profile that a [task or conversation](../architecture/agents/tasks-and-conversations.md) uses, so age doesn't delete a pinned profile version.

## Detection

None, because nothing can report it yet. In the design, the caller gets the error `InputNotFound`.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan refuses the spec, so no workload comes into being. A longer time in `retention.outputImages` keeps images that somebody needs later.
