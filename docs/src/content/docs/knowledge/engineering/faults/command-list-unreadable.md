---
type: Fault
title: The hook has no usable command list
description: The shell hook refuses even a command that the caller meant to allow.
x-afakt-id: 01mb070atmesz99qrkgdb0qshz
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
  - test: "test/e2e/af/af_test.go#TestAF"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/shellguard/shellguard.go
    names: [readList, Refusal]
---

# The hook has no usable command list

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

[The shell hook](../../../manual/reference/commands/af/af-agent-check-command.1.md) needs a file with the commands that the caller allows. It reads the file on each call.

## Effect

The agent can't run a shell command through the hook until the caller fixes the list. That delay gives severity 2.

## Cause

At `d22cf3a92` on Linux, a missing file, a directory, a file without read permission, broken JSON and an empty array all gave the same refusal. The test uses a directory for a read error. Probability is 2, a guess.

## Prevention

The caller can check the file as the user who runs the hook before starting the agent.

## Detection

The answer says `The command list is missing, unreadable or empty.`

## Handling

### What afakt does

It refuses the call. The next call reads the file again.

### What to do

Check the path after `--list` and the file's permissions. Give the hook a JSON array with at least one entry. Each entry needs a program name in `command`.

### Not built yet

Nothing.
