---
type: Fault
title: The connection to a guest breaks
description: The supervisor loses the one connection to its workload, and with it every command, tunnel, and answer.
x-afakt-id: 01mam1k3zsfz394m5ga98bn8nm
x-afakt-fault-status: draft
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
  - test: "internal/adapter/inbound/guestconn/control_test.go#TestLongPauseHealthChecks"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/control_test.go#TestUnknownAnswersEndSession"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/control_test.go#TestAbandonedLimit"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/control_test.go#TestLateAndUnknownAnswers"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestEndedSession"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/save_test.go#TestWatch"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/agent_linux_test.go#TestAgentFailures"
    shows: stand-in
  - test: "internal/adapter/outbound/vz/boottest/boot_test.go#TestClosedSession"
    shows: real-guest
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
---

# The connection to a guest breaks

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Real guest, Stand in |

The supervisor and the guest have one connection for everything: calls, the output of commands, and later the network traffic of an agent.

## Effect

All tunnels and output streams end together. The guest's agent stops without saving the disks, and the guest powers itself off. Everything that runs in the guest ends. If a crash ends the guest at once, the last data a command wrote may still be missing from the workspace disk. Severity is 4, because people lose that work.

## Cause

- **The guest's own program crashes.** On a Mac, it's the first process of the guest, so the kernel panics, and the workload ends [in another way](#detection).
- **The guest breaks a rule of the protocol,** such as the limit on new streams, or sending an answer that nothing waits for (including an unknown, evicted, or duplicate answer ID).
- **The guest recovers from a long pause after the host abandons more than 4,096 sent calls,** although silence alone [doesn't end the connection](guest-stops-answering.md). When a sent call times out or its caller leaves, the host moves its ID into a first-in, first-out set of up to 4,096 abandoned IDs and accepts one late answer for each retained ID. Past that limit, it drops the oldest IDs from the set so a late answer for an evicted ID ends the session as a protocol violation.

The first two come from tests with a guest in the same process. Earlier, at `34fcbfc18`, the host used a shared token bucket for dropped answers (100 a second, burst of 200): the supervisor sent a health check every 5 seconds to a guest that didn't read. The connection held after 190 checks and broke after 250 when the guest resumed. With only 32 KiB of room for unread data, it held after 400 because the rest never left the supervisor. Replacing that rate limit with the 4,096-entry abandoned-ID set lets a recovered guest answer hundreds of queued checks (720 over an hour in `TestLongPauseHealthChecks`) while rejecting forged or duplicate answers at once.

That the guest doesn't save its disks comes from reading the code at `857270600`. In a real virtual machine, the end of the session has a test: the guest powers itself off within a second. Another one ends the guest's program. Nobody has seen a cause happen by itself there, so probability is 2, a guess.

## Prevention

A session has no time limit for silence. The host keeps up to 4,096 sent-and-abandoned call IDs (evicting the oldest first) and drops one late answer for each retained ID without ending the session. When a caller leaves before the writer sends a call, the host forgets the call without adding it to that set. Any unknown, evicted, or duplicate answer ends the session at once as a protocol violation. When a guest doesn't answer a health check, the supervisor also waits a quarter longer before the next one, reducing unnecessary checks and the backlog after silence: even a year takes fewer than 100 checks. In a test, a guest went on after a day and kept its session.

## Detection

A call that was waiting returns `no answer from the guest: guest session ended`. Nobody knows then whether the guest did what it asked. With `call not sent to the guest`, it did nothing. The supervisor writes the reason to its log, such as `guest connection lost`. `exec` and `run` [take it from there](workload-ends-during-command.md). After `guest connection lost`, the reason says that the guest's kernel or its own program may have crashed.

On a Mac, a panic of the guest's kernel doesn't get that far. The kernel restarts after a second, but the supervisor emptied the guest's boot files at the sign-in. macOS then reports that the virtual machine failed, before the connection breaks. `run` now prints `the workload ended: the VM failed: the guest's kernel may have crashed`. Reproduced on a Mac at `f1d15148e` with real workloads, where the guest's program ended with `SIGQUIT`: `run` returned about a second later, in each of 7 runs, then printing `the workload ended: the VM failed`. `images/vm-base/supervisor-test.sh` repeats it. In one run with a changed supervisor that kept the boot files, the guest restarted, the connection broke, and the error said that the kernel may have crashed.

## Handling

### What afakt does

The supervisor closes every tunnel, and then the virtual machine. A command's reader still gets the output that had arrived, and the exit status if that came in time.

This workload can't come back. Its guest never opens a second session, and the supervisor would refuse one too, because it closes the virtual machine's port as soon as the control stream is open. If the connection breaks right after the sign-in, the start fails with `guest connection lost`. Nobody loses work then, because the container hasn't started. The guest may try to sign in for up to a minute more, but its supervisor doesn't listen anymore.

### What to do

Create a new workload, because this one won't come back. Some calls change something outside the workload, such as a push. Check whether they took effect before you repeat them.

### Not built yet

The plan is that the guest connects again within 30 seconds. Its commands then go on, and their output continues where it stopped.
