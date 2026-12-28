---
type: Fault
title: A vendor's program hangs
description: The vendor's program doesn't end, during the check of a new secret, the renewal of a sign-in, or in the person's terminal.
x-afakt-id: 01mamwtq4sfejagyw3t637vmmw
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:47:00Z"
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/secretprovider/claudecode/check_test.go#TestCheckEnds"
    shows: stand-in
  - test: "internal/adapter/outbound/vendortool/tool_test.go#TestOutputEndsChildren"
    shows: stand-in
  - test: "internal/app/secrets/secrets_test.go#TestCheck"
    shows: stand-in
  - test: "internal/app/secrets/service_test.go#TestRenewalRecovery"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/agylogin/refresh_test.go#TestRefreshEnds"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/run_test.go#TestRunCancellation"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/run_test.go#TestRunStopped"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/observe_internal_test.go#TestChildObservationError"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/observe_internal_test.go#TestRunStopExit"
    shows: stand-in
  - test: "internal/driver/linux/terminal/terminal_linux_test.go#TestCheckChild"
    shows: stand-in
  - test: "internal/driver/macos/terminal/terminal_darwin_test.go#TestCheckChild"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [sign-in-not-renewed.md, terminal-left-changed.md]
x-afakt-code:
  - file: internal/app/secrets/secrets.go
    names: [Check, Prepare, Refresh, checkLimit, refreshLimit, guarded]
  - file: internal/adapter/outbound/secretprovider/agylogin/agylogin.go
    names: [Refresh, readTime]
  - file: internal/adapter/outbound/vendortool/tool.go
    names: [Output]
  - file: internal/adapter/outbound/terminaltool/run.go
    names: [Run, observeChild, runResult, terminationGrace]
  - file: internal/driver/linux/terminal/terminal_linux.go
    names: [ChildSignal, CheckChild]
  - file: internal/driver/macos/terminal/terminal_darwin.go
    names: [ChildSignal, CheckChild]
  - file: internal/driver/terminal/host/host_linux.go
    names: [ChildSignal, CheckChild]
  - file: internal/driver/terminal/host/host_darwin.go
    names: [ChildSignal, CheckChild]
  - file: internal/driver/terminal/host/host_windows.go
    names: [ChildSignal, CheckChild]
---

# A vendor's program hangs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

afakt runs `claude` to check a new token, and `agy` to renew a sign-in when a workload uses it. Such a program can wait for a network that never answers, or stop reacting for a reason of its own. The planned sign-in in the person's terminal has the same problem.

## Effect

While `claude` hangs, nobody can add a Claude Code token with a check. Other secrets still work. If `agy` or `codex` hangs, the renewal can fail. The sign-in then works only until its access token ends. After that, [the server refuses the workload's model requests](sign-in-not-renewed.md). Severity is 2, because a person has to try again.

## Cause

A network that drops packets without a reply, or a mistake in the vendor's program. Probability is 3, a guess, as for [a broken network](provider-unreachable.md). Reproduced at `00763aa28` with `afakt server start` on Linux, and stand-ins for the keychain and for `claude`.

A program in the terminal can also react to Ctrl+Z by stopping without afakt. Then nothing reads the keyboard anymore. A stand-in showed that, too. The code of `claude` 2.1.330 stops both together, and after such a stop, `fg` brought both back. afakt doesn't have a command yet that runs a vendor's program there.

## Prevention

None. afakt doesn't change how `claude` talks to the provider, so the time limits and retries are the ones that its maker chose.

## Detection

For a check, the error is `timeout`, with `this took too long`, after 2 minutes. The command that creates a profile says beforehand that the check can take that long.

If a hung `agy` didn't write a new sign-in, the messages are the same as for [any other failed renewal](sign-in-not-renewed.md#detection). Until then, nothing says what the server waits for.

In the terminal, afakt doesn't notice.

## Handling

### What afakt does

A renewal has 45 seconds. The server ends `agy` and its process group 2 seconds before they're over. Then it reads the file, so a new sign-in that `agy` wrote before it hung isn't lost. With the real `agy` 1.6.4 on Linux, and a stand-in for Google that never answered anything after the new token, the renewal succeeded. After a failed renewal, the server waits a minute before it tries again.

After 2 minutes of a check, or when the client leaves, the server kills the program together with its process group, and deletes its folder. The name of the secret is still free. A process that the program started in a session of its own goes on running. The next check doesn't wait for one that hangs.

In the terminal, there's no limit, because a sign-in takes as long as the person needs. If afakt gets a termination signal, it asks the program to end, and kills it after 5 seconds.

When a direct child stops on its own on Linux or macOS, afakt checks the child's current state after each `SIGCHLD` notification and continues it with `SIGCONT`. On Linux, only a stopped child gets one. On macOS, each check sends one to any child that hasn't ended. A stop shows there before the system suspends the child, and a `SIGCONT` before the suspension has no effect. afakt leaves the child's process group, terminal settings, and output unchanged. When the program stops its whole process group together with afakt, the controlling shell handles the stop, and `fg` brings both back. If the state check fails, afakt keeps the error, waits for the child with cancellation active, and may need termination from another terminal.

### What to do

Check the network of the computer with the server, and try again. After a failed renewal, wait a minute first. If `agy` still doesn't renew the sign-in, follow [the steps for that](sign-in-not-renewed.md#what-to-do).

`afakt llm profile create` always checks a new Claude Code token. To store one without `claude`, send it to the server yourself, [as for `agy`](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-an-agy-sign-in-through-the-server), with `"skip_check": true` and the type `claude-code-oauth-token`. Then create the profile with `--secret` and the name of the secret. The first model request shows whether the token works.

Use `fg` in the controlling shell when a whole process group stops in the terminal. If a sign-in still doesn't react (for example, after a failed state check), find afakt's process ID from another terminal, and run `kill` with it. The terminal can still [behave differently](terminal-left-changed.md) afterward.

### Not built yet

Stop observation on Windows isn't built yet. Automatic handling of a program that stops its whole process group without a shell isn't built yet either.
