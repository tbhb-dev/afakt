---
type: Fault
title: The shell hook can't read a call or write its answer
description: A broken stream keeps the hook from answering the harness with a decision.
x-afakt-id: 01mb07cwg2e0wvdp12sn7ssmd5
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-29T06:27:00Z"
x-afakt-fault-step: check
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/cmd/af/af/af_test.go#TestBlockedHookDiagnostic"
    shows: stand-in
  - test: "internal/cmd/af/agent/check-command/check_command_test.go#TestHookDeadline"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/cmd/af/af/af.go
    names: [hookExit]
  - file: internal/cmd/af/agent/check-command/check_command.go
    names: [run, check, answer]
---

# The shell hook can't read a call or write its answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

The harness sends one hook call on standard input and reads a refusal from standard output. Either stream can fail.

## Effect

A broken connection to the hook can block shell commands until someone fixes it. That gives severity 2.

## Cause

At `d22cf3a92` on Linux, empty input and a refusal sent to `/dev/full` each gave status 2. In the test, a sender keeps its pipe open or a reader stops reading the answer. Both calls end with status 2. Probability is 2, a guess.

## Prevention

Close the input after one complete JSON object and keep the reader of the answer open.

## Detection

Look for `expected a hook call for a shell command on standard input`, `write JSON`, or `command check timed out after 5 seconds` on standard error.

## Handling

### What afakt does

On a read error or a write that returns an error, the hook returns 2 to block the call. It also returns 2 after 5 seconds if a stream stalls. A blocked write to standard error can leave the caller without a message.

### What to do

Check that the harness passes a complete [Bash hook call](../../../manual/reference/commands/af/af-agent-check-command.1.md) and can read the answer. Try the example on that page with pipes that work.

### Not built yet

Nothing.
