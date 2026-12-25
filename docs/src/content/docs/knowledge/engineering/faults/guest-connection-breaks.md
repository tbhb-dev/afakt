---
type: Fault
title: The connection to a guest breaks
description: The supervisor loses the one connection to its workload, and with it every command, tunnel, and answer.
x-afakt-id: 01mam1k3zsfz394m5ga98bn8nm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T22:50:00Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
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
  - test: "internal/adapter/inbound/guestconn/control_test.go#TestDroppedAnswers"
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
    names: [droppedPerSecond, received]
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

A new kind of connection between the supervisor and the guest is for everything at once: calls, the output of commands, and the network traffic of an agent. This page is about that one. Workloads still use an older one today.

## Effect

All tunnels and output streams end together. The guest's agent stops without saving the disks, and the guest powers itself off. Everything that runs in the guest ends, and the last seconds of what it wrote can be missing. Severity is 4, because people lose that work.

## Cause

- **The guest's own program crashes.**
- **The guest breaks a rule of the protocol,** such as the limit on new streams.
- **The guest recovers from a long pause,** although silence alone [doesn't end the connection](guest-stops-answering.md). It then answers everything that has arrived meanwhile. The supervisor has stopped waiting for a health check after 2 seconds, and takes at most 200 late answers at once, and then 100 a second. More than that counts as a broken rule.

All three come from tests with a guest in the same process. The first two ran at `8b067635d`. For the third one, at `34fcbfc18`, the supervisor sent a health check every 5 seconds to a guest that didn't read. The connection held after 190 checks, and broke after 250, at the moment when the guest went on. With only 32 KiB of room for unread data, it held after 400 too, because the rest never left the supervisor. The supervisor's code has regular checks now, and [waits longer each time](#prevention) while the guest is silent. Late answers to calls of other kinds still count.

That the guest doesn't save its disks comes from reading the code at `857270600`. In a real virtual machine, only the end of the session has a test: the guest powers itself off within a second. Nobody has seen the causes there, so probability is 2, a guess. No afakt command uses this connection yet. It needs a supervisor and a guest that both do.

## Prevention

A session has no time limit for silence. When a guest doesn't answer a health check, the supervisor's code waits a quarter longer before the next one. Even a year of silence then takes fewer than 100 checks, which is below the limit for late answers. In a test, a guest went on after a day and kept its session.

## Detection

A call that was waiting returns `no answer from the guest: guest session ended`. Nobody knows then whether the guest did what it asked. With `call not sent to the guest`, it did nothing. The supervisor's code gets the reason too, such as `guest connection lost`.

## Handling

### What afakt does

The supervisor closes every tunnel. A command's reader still gets the output that had arrived, and the exit status if that came in time.

This workload can't come back. Its guest never opens a second session, and the supervisor would refuse one too, because it closes the virtual machine's port as soon as the control stream is open. If the connection breaks right after the sign-in, the start fails with `guest connection lost`. Nobody loses work then, because the container hasn't started. The guest may try to sign in for up to a minute more, but its supervisor doesn't listen anymore.

### What to do

Create a new workload, because this one won't come back. Some calls change something outside the workload, such as a push. Check whether they took effect before you repeat them.

### Not built yet

The plan is that the guest connects again within 30 seconds. Its commands then go on, and their output continues where it stopped.
