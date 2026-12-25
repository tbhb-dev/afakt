---
type: Fault
title: A workload can't reach a server on the network
description: A program in a workload connects to a server that's down, or the computer has lost its network.
x-afakt-id: 01mamws91hfej8mgdsd0g35vn4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:05:00Z"
x-afakt-fault-step: connect
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/egress/dialer_internal_test.go#TestDialDeadline"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/connect_test.go#TestStalledTunnels"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/tunnel_test.go#TestTunnelRefusalsAndReset"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/tunnel_test.go#TestTunnelCutOffResets"
    shows: stand-in
  - test: "internal/bootstrap/workload/refusals_internal_test.go#TestRefusalsKeepTheRule"
    shows: stand-in
  - test: "internal/bootstrap/workload/refusals_internal_test.go#TestRefusedAtOnce"
    shows: stand-in
  - test: "internal/adapter/outbound/egress/policy_test.go#TestAllowedOpensNothingElse"
    shows: stand-in
  - test: "internal/adapter/outbound/egress/dialer_internal_test.go#TestDialAllowed"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/egress/dialer.go
    names: [Dial, connectAny, defaultTimeout]
  - file: internal/adapter/inbound/guestconn/connect.go
    names: [connect, relay, defaultWriteTimeout]
  - file: internal/guest/capture/capture.go
    names: [forward, reset, dialTimeout]
  - file: internal/bootstrap/workload/refusals.go
    names: [refusals, record, maxRefused]
  - file: internal/bootstrap/workload/dial.go
    names: [ConnectPublic, publicDial]
  - file: internal/adapter/outbound/vmprovider/view.go
    names: [View]
---

# A workload can't reach a server on the network

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

A workload has no network card. Its programs connect through tunnels in the [connection to the guest](guest-connection-breaks.md), and the supervisor connects to the real server. That one can be down, or the computer can lose its network or its name server.

The parts for this are in place, but nothing starts them yet. Today, a workload gets to its model at most, and the supervisor refuses every other tunnel. For requests to a model, there's [a page of its own](provider-unreachable.md).

## Effect

Downloads, tests, and Git commands in the workload fail. Severity is 2, because work stops until the network is back, without a loss.

## Cause

An outage, or a wrong name. The computer can also change to another network, or [sleep](mac-sleeps.md) for longer than the server keeps a connection open. Computers lose their network from time to time, so probability is 3, a guess, as for [the model provider](provider-unreachable.md). The tests in the repository reproduce it at `34fcbfc18`, with stand-ins for the servers and a simulated clock. Nobody has tried it with a real guest.

## Prevention

None.

## Detection

The program sees its connection open and then break, such as with `connection reset by peer`. It looks the same in all these cases, because the guest doesn't pass on a reason:

- The server is down, or its name has no address.
- afakt refuses the address, because it isn't public.
- The workload already has 64 open connections, or has opened 64 in the last second.

When an address rule or an internal name refuses a connection, the supervisor writes a warning line to its own log, with the rule name, target, protocol, and reason. Other failures, such as a name that doesn't resolve, also go to the supervisor's log. The guest still doesn't get a reason.

## Handling

### What afakt does

It tries one address of the name after the other, for at most 10 seconds in total, and then resets the program's connection. It doesn't try again, so that's up to the program. An open connection that can't send any data for 2 minutes is reset too. A reset never looks like a complete answer. Other connections and commands go on.

For a refused address or internal name, the supervisor records the first refusal of each target under each rule in its log, before returning the refusal to the guest. Each rule keeps at most 1,000 targets. Target 1,001 logs one line saying that the rule's list is full.

### What to do

Run `afakt workload view --local ID` and read the `Log` row to find the supervisor's log. Search that file for `refused a connection of the guest` and read its `rule` field. Because `delete` and `run --rm` remove the supervisor's log, run the command again without `--rm` if you need to read it.

When the log shows `rule="private address"` for a private IPv4 device (RFC 1918) that this workload needs, run it again with `--allow-private ADDRESS:PORT`. The Mac's own addresses remain refused with `rule="the host's own address"`.

If the log doesn't show a refusal rule, try the same address on the computer itself. If it works there, check that the address is public, and that the workload doesn't open more than 64 connections at once. Then run the command again.

### Not built yet

The plan still has a status of its own for a refused address in the guest connection, and a line for each connection that succeeds or ends. A name that a rule refuses would look like one that doesn't exist.
