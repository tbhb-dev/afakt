---
type: Fault
title: A killed program leaves the terminal changed
description: The keys or the display of a terminal work differently, because a program ended without putting the terminal back.
x-afakt-id: 01mamwtq4petcsznb1mrqyqx6j
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:15:00Z"
x-afakt-fault-step: ask
x-afakt-fault-leads-to: cannot-stop
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/support/cliprompt/decoder.go
    names: [next, sequence]
  - file: internal/support/cliprompt/cliprompt.go
    names: [run]
  - file: internal/adapter/outbound/terminaltool/run.go
    names: [Run]
---

# A killed program leaves the terminal changed

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | None | 2 | 2 | 4 | Reproduced | No |

Programs such as `claude` change how a terminal sends keys, and hide its cursor. They put that back when they end. A program that something kills can't, and the next one in the terminal gets keys in a form that it may not know.

## Effect

If the terminal still sends its extended keys, Ctrl+C and Ctrl+D don't reach afakt's prompts, so the person can't cancel. The prompt waits without an end. Severity is 2, because the person has to end it from outside, without a loss.

## Cause

A program that ran in the terminal before afakt can leave it like this, and so can a setting of the terminal. Once afakt runs the vendor's program for a sign-in, that can cause it too. The same can happen to afakt. After something kills it at a prompt, `dash` doesn't show what you type. `bash` repairs that by itself.

Reproduced at `00763aa28` in a terminal on Linux, with a small program that uses afakt's prompt and a stand-in for the vendor's program. Both common forms of extended keys had the effect, the one of the terminal `kitty` and the one of `xterm`. The code of `claude` 2.1.330 turns the first form on. Probability is 2, a guess. [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-claude) shows both prompts since then. It doesn't run a vendor's program itself yet, so only a program from before can cause this today.

## Prevention

afakt restores the terminal's basic settings after the vendor's program and after its own prompts, also after Ctrl+C, a termination signal, or a panic. It doesn't restore the extended keys or the cursor.

## Detection

None from afakt. You notice it when a prompt ignores Ctrl+C, or when the cursor is missing.

## Handling

### What afakt does

Nothing. A prompt drops keys that it doesn't know. The Enter key still ends the prompt for a token after a paste, and `n` still answers a yes-or-no question.

### What to do

Close the terminal's window. To keep it, end afakt from another terminal with `kill` and its process ID, and run `reset` in the first one. That clears the screen.

### Not built yet

Nobody has decided whether prompts read the extended keys, or turn them off first.
