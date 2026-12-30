---
type: Fault
title: A worker loses an output before the server has it
description: The disk with an output is gone or unreadable, or a person ends the workload by force, before the upload ends.
x-afakt-id: 01mb27cd4yfvmsfaxmytwt3anr
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: collect-output
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: assumed
x-afakt-tests:
  - test: "internal/modules/workloads/internal/app/claim_output_internal_test.go#TestWorkerSendsOutputInParts"
    shows: stand-in
  - test: "internal/modules/workloads/internal/app/claim_output_internal_test.go#TestWorkerOutputStops"
    shows: stand-in
x-afakt-code:
  - file: internal/app/workload/content/output.go
  - file: internal/modules/workloads/internal/app/claim_output.go
    names: [sendOutput, sendStream]
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
---

# A worker loses an output before the server has it

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 4 | 2 | 8, critical | Assumed | Stand in |

The worker keeps the [output disk](../architecture/workloads/input-output.md#when-afakt-collects-it) until the server confirms that it has the files. The disk can go away before that.

## Effect

Nobody can get the files back. Severity is 4 because people can lose work.

## Cause

- The disk is gone, or nobody can read it.
- A person ends the workload by force while its worker doesn't answer.
- A person removes the worker by force.

The probability is a guess.

For a claimed start, a stand-in server stores a part and loses the reply. The restarted worker sends the same bytes and offsets from the retained stream. The disk failure follows from the code.

## Prevention

The worker keeps the disk and tries again while it can't reach the server. A delete of the workload waits for the confirmation, unless a person forces it.

## Detection

None in the worker's log for a missing stream file. The worker records `missing` in its end report if it can't find the retained stream. The design gives files from the output disk the reason `OutputLost` once it proves their loss.

## Handling

### What afakt does

The next worker sends retained standard output and standard error after the virtual machine is gone. It waits to confirm the end until the sends succeed or the server stops accepting a stream. A missing stream file after a recorded start, a recorded loss, or a stream rejected at a server limit can leave the output marked missing. The upload keeps the retained files in place.

### What to do

Look in the worker's workload folder for any retained stream files.

### Not built yet

The plan records `OutputLost`. The step has to run again.
