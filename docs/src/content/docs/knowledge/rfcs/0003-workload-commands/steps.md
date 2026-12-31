---
type: RFC Page
title: The order of work
description: The pull requests that are left, with the effect of each one for a person.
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T02:35:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T03:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T07:45:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T16:42:00Z"
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T19:50:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The order of work

## Done

The first version of this RFC had five steps. Main has steps 1 to 3, in the old tree and in what moved from it to `internal/modules/workloads`.

| Step | What it did | State |
| --- | --- | --- |
| 1 | Removed what nothing needed | Done |
| 2 | Made signals and the command's check values of afakt's own, with a relay in the driver | Done |
| 3 | Gave the terminal the reader | Done, without its lint rule against `os` and `syscall` |

The other two, a new loop for `exec` and `shell` and a timer in `run`, gave way to the steps below. These results of their trial are still true:

- **A closed terminal on Linux can fail a read with `EIO`** in place of ending it. In 2,000 tries with a wait in `poll` before the read, that came once. For that reason, afakt treats a failed read like a closed terminal.
- **A wait without a limit hangs.** A canceled start and the wait for a shell's output each need one.
- **The first cause counts.** When the shell's end, a key, and a signal compete, a later one doesn't replace the first.

## What comes first

Steps 4 to 6 don't need what's below, which isn't a step of this RFC. From step 7 on, each step needs it: step 7 directly, and steps 8 to 15 through step 7. Main already has the rest of what the steps need from [the move to the new tree](../0018-module-layout/moving.md): the server's routes for workloads and workers, `afakt-worker-next`, and `afakt-next workload run`.

- The workload proxy keeps the [proxy-server connection](../0019-workload-trust-boundary/processes.md#connections-to-the-server), which `exec`, `attach`, and signals to commands go over. On main, `internal/platform/serverlink` and the supervisor's socket-passing code exist, though `afakt-workload-next` doesn't wire them yet and model requests still use the server's Unix socket. For step 7, `afakt-workload-next` has to wire that connection, and both ends need the [control stream and tunnels](../../engineering/architecture/workloads/vm-control-api.md#from-the-guest-to-the-server) so that the server can open commands and stream their bytes through `afakt-workload-proxy-next`.

## New steps

Each step is one pull request. Nobody has measured their sizes, and a step that gets too large splits along its packages. Paths without a top folder are below `internal/modules/workloads`. Each step needs the steps that it names, and from step 7 on also what the section above lists.

### Step 4: Ctrl-C reaches the command of `run` as `INT`

- **Then a person can** stop a `run` with a call that sends `INT`. A command that cleans up on an interrupt does so, and ends within 15 seconds.
- **The worker** sends its next report at once when the answer to an accepted report has a higher control number. On main, it also [waits out 10 seconds](signals.md#a-stop-can-arrive-too-late) after a new reservation or stop. An answer without anything new still gets the wait, so that a worker can't send reports in a loop.
- **Packages:** `api/workloads/v1`, `api/worker/v1`, the module's root, `internal/domain`, `internal/app`, `internal/store`, `internal/httpapi`, `internal/adapters/vmprovider`, and the worker program.
- **Needs:** nothing more.
- **Proves:** the part of `run-interrupt` inside the workload, with `INT` and with `TERM`. That covers a stop right after the worker's claim.

### Step 5: What `run` does after an interrupt

- **Then a person can** press Ctrl-C and see the rest of the output and the command's status. A second Ctrl-C kills at once, and returns within 2 seconds. Both work while nobody reads the output.
- **Packages:** `internal/cli/afakt/workload/run` and `logs`, `afakt`, `internal/app` and `internal/adapters/vmprovider` for the shorter second stop, and `api/workloads/v1`, `sdk/go`, and `internal/httpapi/workloads` for the request key.
- **Needs:** step 4. A Ctrl-C before the start also needs a route that deletes a workload.
- **Proves:** `run-interrupt`, and with that route `run-interrupted-start`.

### Step 6: `run` and `logs` connect again

- **Then a person can** lose the network for some seconds, and still get every byte of the output once.
- **Packages:** `internal/cli/afakt/workload/run` and `logs`.
- **Needs:** nothing more. The server's output route reads from an offset.
- **Proves:** `run-lost-output`.

### Step 7: Commands in the server's API

- **Then a program can** start a command through the server's API and read its output and status. A repeated request with the same `Idempotency-Key` gets the same command. No command line has it yet.
- **Packages:** `api/workloads/v1`, `sdk/go`, `internal/httpapi/workloads`, `internal/app`, `internal/store`, `internal/platform/serverlink`, and `afaktworkloadproxy`. The server opens commands over the proxy-server connection rather than the supervisor's control socket.
- **Needs:** the [proxy-server connection](../0019-workload-trust-boundary/processes.md#connections-to-the-server) with its control stream and tunnels for commands.
- **Proves:** none by itself.

### Step 8: `exec`

- **Then a person can** run a command in a running workload from another computer. Input, output, and the exit status pass through.
- **Packages:** `internal/cli/afakt/workload/exec`, the package that the commands share, `afakt`, and `internal/app` for the reason of a 137.
- **Needs:** step 7.
- **Proves:** `commands-in-workspace`, `exec-input`, `exec-exit-status`, `exec-own-failure`, `exec-no-answer`, `main-command-ended`.

### Step 9: Ctrl-C and `SIGTERM` in `exec`

- **Then a person can** stop an `exec` with Ctrl-C, also if their laptop sleeps right after. A second Ctrl-C returns within 2 seconds.
- **Packages:** `api/workloads/v1`, `api/guest/v1`, `internal/app`, `afaktworkloadproxy`, the guest's runtime, and `internal/cli/afakt/workload/exec`.
- **Needs:** step 8.
- **Proves:** `exec-interrupt`, `exec-second-interrupt`, `interrupted-input`.

### Step 10: `exec` connects again

- **Then a person can** lose the network or close the terminal. The command goes on with its input open.
- **Packages:** the shared package, `internal/cli/afakt/workload/exec`, and `internal/app` for positions.
- **Needs:** step 8.
- **Proves:** `exec-lost-output`, `exec-disconnect`, `cut-input`.

### Step 11: `attach`

- **Then a person can** get back to a command or a main process. They see its output from the start and can type into it. Ctrl-C does what [`attach`](commands.md#attach) says.
- **Packages:** `internal/cli/afakt/workload/attach`, the shared package, `api/workloads/v1`, `internal/app`, and `afaktworkloadproxy`.
- **Needs:** steps 4, 5, 9, and 10. Without a terminal, Ctrl-C stops a main process with `INT`, and signals a command with `killAfter`. A second Ctrl-C at a main process needs the shorter second stop of step 5.
- **Proves:** none by itself. The leave keys need it.

### Step 12: List and stop commands

- **Then a person can** see the commands of a workload with their IDs, and stop one with `kill --exec`.
- **Packages:** `internal/cli/afakt/workload/view` and `kill`, `api/workloads/v1`, and `internal/app`.
- **Needs:** step 9.
- **Proves:** `stop-command`.

### Step 13: `shell` and the leave keys

- **Then a person can** open a shell and leave it, with Ctrl-P Ctrl-Q or by closing the terminal. `attach` gets them back.
- **Packages:** `internal/cli/afakt/workload/shell` and `exec`, the shared package, `internal/platform/osdrivers/terminal`, `afakt`, and `internal/app`.
- **Needs:** steps 11 and 12. Until this step, the new tree has no leave keys.
- **Proves:** `open-shell`, `shell-resize`, `shell-restores-terminal`, `shell-exit-status`, `shell-no-answer`, `interrupted-start`, `leave-shell`, `leave-keeps-shell`, `closed-terminal`.

### Step 14: `run -i` and `run -it`

- **Then a person can** pass input to the command of a `run`, or give it a terminal.
- **Packages:** `internal/cli/afakt/workload/run`, the shared package, `api/workloads/v1`, `internal/app`, `internal/adapters/supervisor`, and `afaktworkloadproxy`.
- **Needs:** steps 5, 11, and 13.
- **Proves:** `unreadable-input`, `terminal-in-workload`, `run-resize`, `run-restores-terminal`.

### Step 15: The server ends an abandoned `run`

- **Then a person can** close the terminal of a `run` or lose the network. The command stops after 30 seconds, and a shorter break doesn't affect it.
- **Packages:** `internal/app`, `internal/httpapi/workloads`, and `internal/cli/afakt/workload/run`, which no longer stops at once for a lost stream or a `SIGHUP`.
- **Needs:** steps 4, 6, 11, and 14. The server has to hold a connection of the client to know that it's there. Step 4 has the stop with `HUP`, and step 14 has `run -t`.
- **Proves:** `run-disconnect`.
