---
type: Fault
title: The connection to a guest breaks
description: The supervisor loses the one connection to its workload, and with it every command, tunnel, and answer.
x-afakt-id: 01mam1k3zsfz394m5ga98bn8nm
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/inbound/guestconn/connect_test.go#TestEndReasons"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/exec_test.go#TestExecEndsBeforeSession"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/control_test.go#TestUnknownAnswersEndSession"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/control_test.go#TestAbandonedLimit"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/control_test.go#TestLateAndUnknownAnswers"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestEndedSession"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/agent_linux_test.go#TestAgentFailures"
    shows: stand-in
  - test: "internal/modules/workloads/internal/osdrivers/macos/vz/boottest/boot_test.go#TestBoot"
    shows: real-guest
  - test: "internal/modules/workloads/afaktworkloadproxy/module_internal_test.go#TestStaysWithoutItsGuest"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/vmprovider/supervise_test.go#TestSuperviseDecidesWhyTheConnectionEnded"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/guestconn/serve.go
    names: [adopt, choose]
  - file: internal/adapter/inbound/guestconn/session.go
    names: [serve, end, reason]
  - file: internal/adapter/inbound/guestconn/call.go
    names: [Call]
  - file: internal/adapter/inbound/guestconn/control.go
    names: [maxAbandoned, abandonedSet, received]
  - file: internal/adapter/inbound/guestconn/exec.go
    names: [ReadFrame]
  - file: internal/guest/hostconn/session.go
    names: [Connect]
  - file: internal/adapter/supervisor/guest.go
    names: [Start, Ended]
  - file: internal/adapter/supervisor/save.go
    names: [Watch]
  - file: internal/guest/agent/agent_linux.go
    names: [Run]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [supervise]
  - file: internal/adapter/outbound/vmprovider/main.go
    names: [unasked]
  - file: internal/modules/workloads/afaktworkloadproxy/containers.go
    names: [disconnected]
  - file: internal/modules/workloads/internal/adapters/vmprovider/serve.go
    names: [supervise]
---

# The connection to a guest breaks

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Real guest, Stand in |

The supervisor and the guest have one connection for everything: calls, the output of commands, and the network traffic of the programs in the workload.

## Effect

All tunnels and output streams end together. The guest's agent stops without saving the disks, and the guest powers itself off. Everything that runs in the guest ends. If a crash ends the guest at once, the last data a command wrote may still be missing from the workspace disk. Severity is 4, because people lose that work.

## Cause

- **The guest's own program crashes.** With `afakt`, it's the first process of the guest, so the kernel panics. In a workload from `af-next`, the first process starts this program and powers the guest off when it ends, so the kernel doesn't panic. Either way, the workload ends [in another way](#detection).
- **The guest breaks a rule of the protocol.** It passes the limit on new streams, for example, or sends an answer that nothing waits for.

Tests with a guest in the same process cover a closed connection and broken rules. In a real virtual machine, one test ends the session, after which the guest powers itself off, and another one ends the guest's program. Only the claim that the guest doesn't save its disks comes from reading the code, at `857270600`. Probability is 2. That's a guess, because nobody has seen a cause happen by itself in a real virtual machine.

## Prevention

[Silence alone](guest-stops-answering.md) doesn't end a session. If a call times out or its caller leaves, the supervisor still accepts one late answer to it. It remembers 4,096 such calls, and an answer to an older one ends the session. A paused guest can't get that far, because its 64 KiB of room for unread data has no space for that number of calls.

When a guest doesn't answer a health check, the supervisor also waits a quarter longer before the next one: even a year takes fewer than 100 checks. In a test, a guest went on after a day and kept its session.

## Detection

The supervisor writes the reason to its log. `exec` and `run` [print it](workload-ends-during-command.md#detection) after the words “the workload ended”.

- **The connection closed or broke:** `guest connection lost: the guest's kernel or its own program may have crashed`. If it breaks while the workload still starts, the error has only `guest connection lost`.
- **The guest broke a rule:** `guest broke the rules of the protocol`, `guest exceeded a connection limit`, or `guest opened a stream that isn't allowed`.
- **The guest sent an answer that nothing waits for:** `guest broke the rules of the protocol: an answer that no call waits for`.

On a Mac, a panic of the guest's kernel doesn't get that far. The kernel restarts after a second, but the supervisor emptied the guest's boot files at the sign-in. macOS then reports that the virtual machine failed, before the connection breaks. `run` prints `the workload ended: the VM failed: the guest's kernel may have crashed`. Reproduced on a Mac at `f1d15148e` with real `afakt` workloads, where the guest's program ended with `SIGQUIT`: `run` returned about a second later, in each of 7 runs. `images/vm-base/supervisor-test.sh` repeats it. In one run with a changed supervisor that kept the boot files, the guest restarted, the connection broke, and the error said that the kernel may have crashed.

On Linux, a panic of the guest's kernel restarts the guest too, and that ends the virtual machine. The error can then be `the workload ended: the VM ended by itself`, without a word about a crash. This comes from reading the code.

In a workload from `af-next`, the [workload proxy](../../rfcs/0019-workload-trust-boundary/processes.md#who-does-what) has the connection. It reports its end and stays, and the supervisor finds the reason:

- **The virtual machine ends within a second:** the log has how it ended, such as `the VM failed: the guest's kernel may have crashed`. After a crash of the guest's own program, the guest powers off, and the log says `the VM ended by itself`, without a word about a crash. This comes from reading the code.
- **Somebody asked for a stop:** the instance ends as stopped.
- **The virtual machine still runs:** `the guest's connection ended`. The supervisor destroys it, and the instance ends as `lost`.
- **The guest broke a rule:** `the guest broke the protocol of its connection`.

An exit code that had arrived before still counts.

## Handling

### What afakt does

The supervisor closes every tunnel, and then the virtual machine. A command's reader still gets the output that had arrived, and the exit status if that came in time.

This workload can't come back. Its guest never opens a second session, and the supervisor would refuse one too, because it closes the virtual machine's port as soon as the control stream is open. If the connection breaks right after the sign-in, the start fails with `guest connection lost`. Nobody loses work then, because the container hasn't started.

### What to do

This workload won't come back, so create a new one. Unless `run --rm` has deleted it, the old one still has its files until you run `delete`, and you can't undo that. [Copy them](main-process-ends-first.md#what-to-do) first if you need them.

Some calls change something outside the workload, such as a push. Check whether they took effect before you repeat them.

### Not built yet

The plan is that the guest connects again within 30 seconds. Its commands then go on, and their output continues where it stopped.
