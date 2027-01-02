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
  - file: internal/domain/agent/commands.go
    names: [ParseAllowedCommands]
  - file: internal/domain/agent/settings.go
    names: [ValidateExecutionSettings, validCommands]
---

# The hook has no usable command list

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

[The shell hook](../../../manual/reference/commands/af/af-agent-check-command.1.md) reads the commands that the caller allows from the variable `AFAKT_ALLOWED_COMMANDS`, on each call.

## Effect

The agent can't run a shell command through the hook until the caller fixes the list. That delay gives severity 2.

## Cause

In the tests, a missing variable, broken JSON, an unknown field, a repeated command and a list over 8 KiB all give status 2. An empty array is a valid list that allows nothing. Probability is 2, a guess.

## Prevention

The caller can try the list with one hook call before starting the agent. The [server](../../../manual/reference/commands/afakt/afakt-server-start.1.md#start-an-agent-launch) and the worker check the same JSON that the hook gets. The server also refuses a list for an image that hasn't passed the tests of the hook.

## Detection

Standard error says `the list of allowed commands is missing or invalid`.

## Handling

### What afakt does

It returns 2 to block the call.

### What to do

Give the hook's environment a JSON array in `AFAKT_ALLOWED_COMMANDS`. Each entry needs a program name in `command`, and each command stands in the list once.

### Not built yet

Nothing.
