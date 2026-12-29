---
type: Fault
title: The shell hook can't log a refusal
description: The harness gets a refusal that the caller can't see in the workload's standard error.
x-afakt-id: 01mb07cwg6earb7vr03jb67mpr
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-29T06:27:00Z"
x-afakt-fault-step: log
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/shellguard/shellguard.go
    names: [Log]
---

# The shell hook can't log a refusal

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | None | 1 | 2 | 2 | Reproduced | No |

The shell hook tries to write each refusal to the standard error of process 1. A file permission can prevent that write even when the harness can read the answer.

## Effect

The caller misses a line in the log. The agent still gets the refusal, so severity is 1.

## Cause

At `d22cf3a92` on Linux, the user couldn't access `/proc/1/fd/2`. A piped call still got a refusal. From the code, a failed write after opening the file has the same effect. Probability in a workload is 2, a guess.

## Prevention

None.

## Detection

None. The answer has `deny` but the log lacks the line that starts with `af: refused:`.

## Handling

### What afakt does

It sends the same decision to the harness even if it can't log the refusal.

### What to do

Check the decision in the hook's output. Check where the workload sends the standard error of process 1 and whether the user who runs the hook can write there.

### Not built yet

Nothing.
