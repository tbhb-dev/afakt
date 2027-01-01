---
type: Fault
title: A main process doesn't get its whole stored input
description: The workload proxy can't open, write, or end the input that was stored for a main process. The workload then ends.
x-afakt-id: 01mb6c4m6afrzr3510e6grfbjh
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T15:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: stop
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/adapters/supervisor/input_internal_test.go#TestSuperviseNeverEndsACutInput"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/input_internal_test.go#TestSuperviseLetsACommandIgnoreItsInput"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/supervisor/session.go
    names: [feed]
  - file: internal/modules/workloads/internal/adapters/supervisor/orders.go
    names: [input]
  - file: internal/modules/workloads/afaktworkloadproxy/containers.go
    names: [SendInput]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# A main process doesn't get its whole stored input

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Stop | 3 | 2 | 6, critical | Reproduced | Stand in |

A workload can have [stored input](../../rfcs/0019-workload-trust-boundary/processes.md#information-from-the-supervisor) for its main process, such as the prompt of an agent. The supervisor gives it to the workload proxy, which opens the process's input, writes the whole text, and then ends it.

## Effect

The workload ends although its main process may have started work. People lose whatever of that work isn't on the workspace disk yet. The process never sees the end of a cut input, so it doesn't take a part for the whole. Severity is 3.

## Cause

The guest refuses to open the input or breaks off while the proxy writes it or ends it. A break of the connection to the guest or to the proxy does the same. The probability is a guess.

## Prevention

None.

## Detection

The supervisor's log has `the main process didn't get its whole input`, followed by the reason, which can have the guest's words.

## Handling

### What afakt does

After a failure, the supervisor waits a moment for the main process to end. A command may end without reading its whole input, which is no failure. Otherwise, the supervisor ends the boot.

### What to do

Start the workload again. If it fails again, report the reason from the log.

### Not built yet

No test has a real guest refuse to open or to end an input. The tests cut it with a stand-in.
