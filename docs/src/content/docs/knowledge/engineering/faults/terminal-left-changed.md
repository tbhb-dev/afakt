---
type: Fault
title: A killed program leaves the terminal changed
description: The keys or the display of a terminal work differently, because a program ended without putting the terminal back.
x-afakt-id: 01mamwtq4petcsznb1mrqyqx6j
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:50:00Z"
x-afakt-fault-step: ask
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/support/cliprompt/cliprompt_internal_test.go#TestConfirm"
    shows: stand-in
  - test: "internal/support/cliprompt/secret_internal_test.go#TestInputWhileWorking"
    shows: stand-in
  - test: "test/e2e/afakt/afakt_test.go#TestSignInHidesInput"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/run_test.go#TestRunKilledDisplay"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/run_test.go#TestRestoreDisplay"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/run_test.go#TestRestoreDisplayError"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/run_test.go#TestRunDisplayExit"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/support/cliprompt/decoder.go
    names: [next, sequence, key]
  - file: internal/support/cliprompt/cliprompt.go
    names: [run, hide, ignore, Close]
  - file: internal/adapter/outbound/terminaltool/run.go
    names: [Run, restoreDisplay]
---

# A killed program leaves the terminal changed

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | None | 1 | 2 | 2 | Reproduced | Stand in |

Programs such as `claude` change how a terminal sends keys, and hide its cursor. They put that back when they end. A program that something kills can't, and the next one in the terminal gets keys in a form that it may not know.

## Effect

The cursor is still hidden, and the terminal still sends its extended keys. Ctrl+C and Ctrl+D end afakt's prompts all the same, but a program that doesn't know these keys ignores them. Severity is 1, because it's a leftover that `reset` clears.

## Cause

A program that ran in the terminal before afakt can leave it like this, and so can a setting of the terminal. Once afakt runs the vendor's program for a sign-in, that can cause it too. The same can happen to afakt. From its first question until it ends, the terminal hides what you type. If something kills afakt in that time, `dash` still doesn't show it afterward. After `kill -KILL`, `bash` repairs that by itself, but after `kill -QUIT` it doesn't.

Reproduced at `00763aa28` in a terminal on Linux, with a small program that uses afakt's prompt and a stand-in for the vendor's program. The terminal went on sending extended keys, in the form of the terminal `kitty` or in the one of `xterm`. At that commit, the prompts ignored Ctrl+C in both. The code of `claude` 2.1.330 turns the first form on. Probability is 2, a guess. [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-claude) shows the prompt for a token since then. It doesn't run a vendor's program itself yet, so only a program from before can cause this today.

## Prevention

The terminal runner saves the terminal settings before starting a program and restores them when it returns. After its own prompts, afakt also restores those settings as its last step, including after Ctrl+C, a termination signal, or a crash of the command. It can't after `SIGKILL`, `SIGQUIT`, or a crash in a part of afakt that runs beside the command. While the terminal hides the input, Ctrl+Z and Ctrl+\ do nothing, because the shell would then get the next paste.

## Detection

None from afakt. You notice it when the cursor is missing, or when another program ignores Ctrl+C.

## Handling

### What afakt does

After a child dies from a signal, the runner writes controls to restore one level of Kitty's extended keys and reset xterm's modified keys. It also asks the terminal to show the cursor. The runner does this when it sends `SIGKILL` after the five-second cancellation grace period, too. It writes the controls when the child's output and input files identify the same terminal. It leaves redirected output and ordinary exits alone, including a program that exits with code 130 or 137.

Tests with a child and a pseudo-terminal check the bytes and settings after a signal ends the child. They also check the error from a failed display write. A successful write only shows that the terminal accepted the bytes.

Today you run the sign-in program yourself. When it leaves the terminal changed, afakt's prompts read Ctrl+C and Ctrl+D in both forms and drop every other extended key.

After `claude`, only `Esc` and keys together with Ctrl or Alt arrive in the new form. The Enter key still ends the prompt for a token after a paste, and `n` still answers a yes-or-no question. Another program can make the terminal send all keys that way. Then Enter, Backspace, and letters do nothing at a prompt, but a paste, Ctrl+C, and Ctrl+D still work.

With a keyboard layout that has no Latin letters, such as a Cyrillic one, `kitty` can send Ctrl+C without the matching Latin letter. The prompt then drops it.

### What to do

Press Ctrl+C to leave a prompt, after a switch to a Latin keyboard layout if you use another one. Then run `reset`, which clears the screen. If you can't type that, close the terminal's window.

### Not built yet

Direct sign-in through the terminal runner still needs a caller. The runner covers one keyboard mode and assumes a visible cursor at startup. If a program leaves the terminal in the alternate screen, the terminal goes away, or a signal ends afakt itself before cleanup, use the steps above.
