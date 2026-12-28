---
type: Fault
title: A killed program leaves the terminal changed
description: The keys or the display of a terminal work differently, because a program ended without putting the terminal back.
x-afakt-id: 01mamwtq4petcsznb1mrqyqx6j
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:50:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/support/cliprompt/cliprompt_internal_test.go#TestConfirm"
    shows: stand-in
  - test: "internal/support/cliprompt/extended_internal_test.go#TestExtendedKeys"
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
  - file: internal/app/workload/shell.go
    names: [console]
  - file: internal/app/workload/wait.go
    names: [openKeyboard]
  - file: internal/adapter/outbound/terminaltool/console.go
    names: [Raw, Restore]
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

The cursor is still hidden, and the terminal still sends its extended keys. Ctrl+C and Ctrl+D end afakt's prompts all the same, but a program that doesn't know these keys ignores them. If something killed afakt itself, the terminal may not show what you type. Severity is 1, because it's a leftover that `reset` clears.

## Cause

The change can come from:

- **Programs in a workload.** `afakt workload shell` and `afakt workload run -it` connect them to your terminal. If something kills such a program, its changes stay. The same happens if you leave `shell` with Ctrl+P and Ctrl+Q while the program runs.
- **An earlier program,** which ran before afakt, or a setting of the terminal.
- **afakt itself.** It changes the terminal's mode from its first question until it ends, and while `shell` or `run -it` connects a program to it. If something kills afakt in that time, the mode stays.

Reproduced at `00763aa28` in a terminal on Linux, with a small program that uses afakt's prompt and a stand-in for the vendor's program. That terminal went on sending extended keys, in the form of the terminal `kitty` or in the one of `xterm`. After something killed the prompt, `dash` didn't show what someone typed. `bash` repaired that by itself after `kill -KILL`, but not after `kill -QUIT`. In its code, `claude` 2.1.330 turns on the form of `kitty`. For `shell` and `run -it`, the evidence is the code at `83f511828`. Probability is 2, a guess.

## Prevention

afakt puts the terminal's mode back when it ends after a prompt, and when `shell` or `run -it` ends. That includes Ctrl+C at a prompt, a termination signal, and a crash of the command. It can't after `SIGKILL`, `SIGHUP`, `SIGQUIT`, or a crash in a part of afakt that runs beside the command. At a prompt, Ctrl+Z and Ctrl+\ do nothing, because the shell would then get the next paste.

## Detection

None from afakt. You notice it when the cursor is missing, or when another program ignores Ctrl+C. If something killed afakt itself, the terminal may not show what you type.

## Handling

### What afakt does

When `shell` or `run -it` ends, afakt restores only the terminal's mode. The extended keys, the hidden cursor, and the screen of a killed program stay.

At a prompt, afakt reads Ctrl+C and Ctrl+D in both forms and drops every other extended key. After `claude`, only `Esc` and keys together with Ctrl or Alt arrive in the new form. Enter still ends the prompt for a token after a paste, and `n` still answers a yes-or-no question. Another program can make the terminal send all keys that way. Then Enter, Backspace, and letters do nothing at a prompt, but a paste, Ctrl+C, and Ctrl+D still work.

With a keyboard layout that has no Latin letters, such as a Cyrillic one, `kitty` can send Ctrl+C without the matching Latin letter. The prompt then drops it.

### What to do

1. Press Ctrl+C to leave a prompt, after a switch to a Latin keyboard layout if you use another one.
2. Run `reset`, which clears the screen. If Enter does nothing, press Ctrl+J instead.
3. If the window still shows the program's screen, run `tput rmcup`.

When you can't type that, the terminal's window has to go. Closing it [stops the command](run-client-disconnects.md) of a `run -it` that still runs there, and with `--rm` it also deletes the workload and its files. Copy what you need first, with `afakt workload exec` from another terminal. Then close the window.

### Not built yet

Nobody has decided whether `shell` and `run -it` should also undo what a killed program changed.

afakt has a runner for the vendor's program of a sign-in, but nothing calls it yet. Today, [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-claude) only asks for a token. If a signal ends the program, and its input and output are the same terminal, the runner shows the cursor again. It also restores one level of the extended keys of `kitty` and resets those of `xterm`. The alternate screen stays.
