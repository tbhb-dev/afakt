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
x-afakt-tests:
  - test: "internal/cmd/af/agent/check-command/check_command_test.go#TestHookDeadline"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/shellguard/shellguard.go
    names: [Log]
  - file: internal/cmd/af/agent/check-command/check_command.go
    names: [run, answer]
---

# The shell hook can't log a refusal

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | None | 1 | 2 | 2 | Reproduced | Stand in |

The shell hook tries to write each refusal to the standard error of process 1. A file permission can prevent that write even when the harness can read the answer.

## Effect

The caller misses a line in the log. The harness still blocks the command, so severity is 1.

## Cause

At `d22cf3a92` on Linux, the user couldn't access `/proc/1/fd/2`. A piped call still got a refusal. From the code, a failed write after opening the file has the same effect. The test uses a pipe with no reader to make the log write hang. Probability in a workload is 2, a guess.

## Prevention

None.

## Detection

Look for `deny` in the answer without a matching `af: refused:` line in the log. If the write hangs, look for `command check timed out after 5 seconds` on standard error.

## Handling

### What afakt does

If the log returns an error, the check still sends the refusal. If opening or writing the log hangs, the check ends with status 2 after 5 seconds.

### What to do

Check the decision in the hook's output. Check where the workload sends the standard error of process 1 and whether the user who runs the hook can write there.

### Not built yet

Nothing.
