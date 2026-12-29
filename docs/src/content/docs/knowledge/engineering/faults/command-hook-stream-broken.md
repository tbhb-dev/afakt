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
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/cmd/af/agent/check-command/check_command.go
    names: [check, answer]
---

# The shell hook can't read a call or write its answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | Fail | 2 | 2 | 4 | Reproduced | No |

The harness sends one hook call on standard input and reads a refusal from standard output. Either stream can fail.

## Effect

A broken connection to the hook can block shell commands until someone fixes it. That gives severity 2.

## Cause

At `d22cf3a92` on Linux, empty input and a refusal sent to `/dev/full` each gave status 2. From the code, a read waits for the sender to close its end. Probability is 2, a guess.

## Prevention

Close the input after one complete JSON object and keep the reader of the answer open.

## Detection

Look for `expected a hook call for a shell command on standard input` or `write JSON` on standard error.

## Handling

### What afakt does

On a read error or a write that returns an error, the hook returns 2 to block the call.

### What to do

Check that the harness passes a complete [Bash hook call](../../../manual/reference/commands/af/af-agent-check-command.1.md) and can read the answer. Try the example on that page with pipes that work.

### Not built yet

Nothing.
