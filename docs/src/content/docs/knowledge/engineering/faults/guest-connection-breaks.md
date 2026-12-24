---
type: Fault
title: The connection to a guest breaks
description: The supervisor loses the one connection to its workload, and with it every command, tunnel, and answer.
x-afakt-id: 01mam1k3zsfz394m5ga98bn8nm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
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
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/guestconn/serve.go
    names: [adopt, choose]
  - file: internal/adapter/inbound/guestconn/session.go
    names: [serve, end, reason]
  - file: internal/adapter/inbound/guestconn/call.go
    names: [Call]
  - file: internal/adapter/inbound/guestconn/exec.go
    names: [ReadFrame]
  - file: internal/guest/hostconn/session.go
    names: [Connect]
---

# The connection to a guest breaks

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

A new kind of connection between the supervisor and the guest is for everything at once: calls, the output of commands, and the network traffic of an agent. This page is about that one. Workloads still use an older one today.

## Effect

All tunnels and output streams end together. The commands may run on in the guest, but nothing connects to it again. Severity is 4, because people lose that work.

## Cause

The guest's own program crashes, or it breaks a rule of the protocol, such as the limit on new streams. A guest that's only silent [keeps its connection](guest-stops-answering.md), even after a long pause. Reproduced at `8b067635d` with a guest in the same process. Nobody has seen it with a real one, so probability is 2, a guess. No afakt command uses this connection yet. It needs a supervisor and a guest that both do.

## Prevention

A session has no time limit for silence.

## Detection

A call that was waiting returns `no answer from the guest: guest session ended`. Nobody knows then whether the guest did what it asked. With `call not sent to the guest`, it did nothing. The supervisor's code gets the reason too, such as `guest connection lost`.

## Handling

### What afakt does

It closes every tunnel. The reader of a command still gets the output that had arrived, and the exit status if that came in time. The guest can't open a second session yet. The supervisor would refuse one too, because it allows one session for each workload once the control stream is open.

### What to do

Check in the workload whether the call took effect before you repeat it.

### Not built yet

The plan is that the guest connects again within 30 seconds. Its commands then go on, and their output continues where it stopped.
