---
type: RFC Page
title: The order of work
description: The pull requests of the change with their files and sizes, and what a trial of them ran, step by step.
x-afakt-id: 01mawqpb0yek8ske7ntr9fpn9x
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-27T21:49:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-5
      at: "2026-12-27T21:49:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T06:50:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The order of work

## Steps

`af pr size` counted the lines that each step adds against the one before it, tests included. Docs don't count.

| Step | Files | Added lines of code, and all added lines | Docs |
| --- | --- | --- | --- |
| 1. What goes | In `app/workload`: `exec.go`, `killed.go`, `repository.go`, `shell.go`, and their four tests | 99 and 125 on main, 95 and 120 on the `Service` | The architecture page `command-path`, the fault page `repository-copy-fails` |
| 2. Domain values and signals | `.go-arch-lint.yml`. In `app/workload`: `BUILD.bazel`, `exec.go`, `killed.go`, `service.go`, `shell.go`, `start.go`, `wait.go`, and their tests. In the terminal adapter: `attend_test.go` and `shell_test.go`. In `domain/workload`: `BUILD.bazel`, `workload.go`, and `command.go` with its test, which move there. In `driver/signals`: `signals.go`, `signals_unix_test.go`, and `BUILD.bazel`. The requirements `main-command-ended` and `exec-second-interrupt` | 174 and 216 | None |
| 3. The terminal and the lint rule | In the terminal adapter: `console.go`, `console_test.go`, and `shell_test.go`. In `app/workload`: `service.go`, `shell.go`, `wait.go`, `shell_internal_test.go`, and `start_internal_test.go`. In `cmd/afakt`: `factory.go`, `root/workload_test.go`, and `workload/shell/shell_test.go`. The end-to-end test of `shell` and the requirement `open-shell`. A second pull request has only the rule, because the settings of a linter change alone: `.golangci.yml`, its copy in `rules/go`, and `test/lint/golangci_config_test.sh` | 76 and 91, then 4 and 18 for the rule | None |
| 4. `exec` and `shell` | In `app/workload`: `exec.go`, `shell.go`, `wait.go`, `repository.go`, `exec_internal_test.go`, and `shell_internal_test.go`. `async` moves from `repository.go` to `exec.go`. In the terminal adapter: `shell_test.go` | 246 and 350, and 360 and 513 on Linux with [the time limits](#time-limits) | The fault page `client-disconnects` names `converse` and `afterCut` in place of `killUnreachable`, and `guest-stops-answering` and `supervisor-hangs` name `afterCut` |
| 5. `run` | `wait.go`, `wait_internal_test.go`, and the end-to-end script `local.txt` | 7 and 9 without the `KILL` after Ctrl-C, and not counted with it | The manual page of `run` |

The patches that ran on Linux differ from the trial in two fixes in step 2, and in `TestPollClosed` and the time limits in step 4 ([On Linux](#on-linux)).

Step 1 (tbhb-dev/afakt#2076) and the `Service` (tbhb-dev/afakt#2092) are on main. Step 2 needs both, because it retypes `Service.Signals`. Steps 3, 4, and 5 each need the step before. Before step 2, main gets the draft [requirements](behaviors.md#requirements), and each step sets the status of its own.

The fault page `client-disconnects` names `begin` and `interrupt` in `exec.go`, and both stay there. After step 4, the pages under `docs/src` and the rules under `rules/` name only tests and functions that stay.

## Lines of code in the package

`scc` counted the files of `internal/app/workload`, without tests, blank lines, and comments. Before is the tip of the `Service` work. After is step 5 with the time limits, which add 2 lines to `exec.go` and 5 to `shell.go`.

| Files | Before | After |
| --- | --- | --- |
| `exec.go` | 253 | 238 |
| `shell.go` | 205 | 236 |
| `wait.go` | 197 | 194 |
| `repository.go` | 257 | 207 |
| `killed.go` | 41 | 34 |
| `command.go` | 22 | 0, in `domain/workload` now |
| `attend.go`, `leave.go`, and `agent.go` | 138 | 138 |
| The files above | 1,113 | 1,047 |
| The package, with the files of the `Service` | 1,390 | 1,323 |

The tests have 2,128 lines at the tip of the `Service` work and 2,275 after step 5.

## The trial on macOS

The trial isn't on GitHub. It ran in a local clone, on macOS with Go 1.27.5, and it starts from the tip of the `Service` work, `acf1bda3a`, on main at `6888686de`. Its step 1 is an earlier form of tbhb-dev/afakt#2076, moved onto the `Service`. [Commands](commands.md) shows the code of `begin`, `killWithin`, and the shell's loop as the trial has it with [the time limits](#time-limits). Its commits come from before the two fixes that the runs on Linux found.

At each step's own commit, `go vet` and `go test -count=1 -race` ran on the packages that the step changes.

| Step | Commit | Packages | Result |
| --- | --- | --- | --- |
| 1 | `4ac6fde56` | `app/workload` | Passed |
| 2 | `767b066b6` | `app/workload`, `domain/workload`, the terminal adapter, `driver/signals`, `driver/signals/host`, and `driver/macos/signals`. `go vet` with `GOOS=linux` and `GOOS=windows` checked `driver/linux/signals` and `driver/windows/signals` | Passed |
| 3 | `75c0fed4b` | `app/workload`, the terminal adapter, and `factory`, `root`, and `workload/shell` under `cmd/afakt` | Passed |
| 4 | `800874ebf` | `app/workload` and the terminal adapter | Passed |
| 5 | `5c0a53b20` | `app/workload` | Passed |

At step 5, the trial also ran these checks.

- **Tests with `-race`:** `app/workload`, `domain/workload`, the terminal adapter, `driver/signals` with `driver/signals/host`, `bootstrap/localworkload`, and every package under `cmd/afakt` passed together.
- **`begin` with a command that ends at once:** `TestBeginEndsAtOnce` uses a process whose `Wait` returns status 7 at once. Without a signal, all 2,000 runs gave status 7 and no error. With a signal already waiting, each run gave `maybeStarted` or `commandEnded`, and the exit came first in 0 to 10 of 2,000, over seven runs. In that test, the start seldom comes before a waiting signal. `TestExecInterruptedDuringStart`, `TestInterruptedDuringKill`, and `TestInterruptedBeforeStart` cover the orders without depending on timing.
- **Each case of the shell's loop** has its test. Changes to the code showed that the tests catch a broken rule:
  - Without the case for the terminal in `afterCut`, `TestShellTerminalReadFails` and `TestShellLosesTerminal` fail.
  - With `io.EOF` as the one sign of a closed terminal, `TestShellTerminalReadFails` fails for the other error.
  - Without `cancel()` after a failed write, `TestShellKeepsStatusAfterInputError` deadlocks.
- **Lint:** `golangci-lint` for macOS, Linux, and Windows found nothing new. `go-arch-lint` gave one notice, for `third_party/analyzers.go`, which no step changes. `golangci_config_test.sh` passed, and it failed without the new rule.
- **Docs:** `af kb check` didn't find errors.
- **`TestCheckCommand`** fails when the message changes by one character.

## On Linux

Patches rebuilt from the steps ran on Ubuntu 26.04.1 LTS with Linux 7.0.0-43-generic, on x86_64 with KVM. Each check took one commit at a time, against the commit before it.

1. `bazelisk run //cmd/af -- pr check --base BASE --hook --plain`
2. `bazelisk test --test_output=errors //:deadcode_test //:vale_test`
3. At steps 1 and 5 only: `bazelisk test --test_output=errors --flaky_test_attempts=1 //test/e2e/workload:workload_test //ci/select/... //internal/bootstrap/... //test/layers/... //test/systems/...`. `//test/e2e/workload:workload_test` boots a real guest.

| Step | Commit | `af pr check` | Unused code and Vale | Guest tests |
| --- | --- | --- | --- | --- |
| 1 | `b24b67760` | Passed, with 23 of 24 changed lines covered | 2 of 2 passed | 10 of 10 passed, without `lose-terminal`, because the base of step 1 is older than that case |
| 2 | `ba0db4de4` | Passed, 18 of 22 | 2 of 2 passed | Not run |
| 3 | `168fa9626` | Passed, 19 of 19 | 2 of 2 passed | Not run |
| 4 | `d467954a0` | Passed, 63 of 65 | 2 of 2 passed | Not run |
| 5 | `6409373d5` | Passed, 4 of 4 | 2 of 2 passed | 10 of 10 passed, with `lose-terminal` |

- **`lose-terminal` with a real guest ran once,** at step 5's commit, which holds steps 1 to 4 too. Steps 2, 3, and 4 had no guest run of their own. The result line was `//test/e2e/workload:workload_test PASSED in 14.9s`.
- **The base of steps 2 to 5** is a local merge of step 1, tbhb-dev/afakt#2092, and main at `e0a47f1e7`. Step 1 is on main in a later form, as `c659a6577`. The others get new IDs when they're rebuilt on main.
- **The first runs found two faults,** and step 2 fixes both. The trial on macOS still has them.
  - No test made the `err != nil` branch of `CheckCommand` true, and `af pr check` failed on coverage.
  - `host_test.go` in `driver/signals/host` imported `internal/domain/workload`, and `//test/systems:systems_test` failed.

## Time limits

The first version of the trial could wait without a limit for a canceled start and for the exit of a shell. Main has the same gaps. The trial's loop also let a later cause replace the first one, which main doesn't. Commit `2e993e1a6`, on top of step 5, fixes this. It belongs to step 4.

- **Before the fix,** `TestBeginStuckStart` and `TestShellStalledOutput` failed, because nothing ended the wait.
- **With it,** `app/workload` and the terminal adapter passed with `-race` on macOS, and the tests of the loop and of `begin` passed 20 times in a row.
- **Changes to the code** showed that the tests catch a broken rule:
  - If a later signal or a later input error can replace the cause, `TestShellStalledOutput` fails.
  - It also fails with a longer `exitWait`, and with a `KILL` after a closed terminal.
  - Without `startGrace`, `TestBeginStuckStart` deadlocks. With 50 ms, `TestExecInterruptedDuringStart` fails.
- **On Linux,** `af pr check` passed against step 5, with 7 of 7 changed lines covered. The tests of the packages passed, and so did `//test/e2e/workload:workload_test`, which runs commands and a shell in real virtual machines.

## A closed terminal on Linux

A program outside the repository opened a `pty`, closed the window's side, and read the program's side. It tried each case 2,000 times.

| The window closes | End of the input | `EIO` | Interrupted by a signal |
| --- | --- | --- | --- |
| Before the read | 2,000 | 0 | 0 |
| During a wait with `poll`, before the read | 1,991 | 1 | 8 |
| During a blocking read | 1 | 1,999 | 0 |

afakt's Linux driver waits with `select` or `poll` before it reads, so the second row is its case. There, `EIO` came once in 2,000 tries, and it's the reason that every failed read counts as a closed terminal. `TestPollClosed` in the Linux terminal driver, new in step 4, tries 500 times. While the window closes, it accepts the end of the input or `EIO`, and after that only the end of the input.

## Not tried

- Step 5 with the `KILL` after Ctrl-C. The trials on macOS and Linux set it only after a `SIGTERM`.
- Any test on Windows. Lint ran for it.
- `lose-terminal` on one step alone, and on step 1.
- On macOS, `bazel test` and the end-to-end tests with a real guest.
