---
type: Fault
title: A workload can't reach a server on the network
description: A program in a workload can't connect, because a server or the computer's network is down, or afakt refuses the connection.
x-afakt-id: 01mamws91hfej8mgdsd0g35vn4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:05:00Z"
x-afakt-fault-step: connect
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/egress/dialer_internal_test.go#TestDialDeadline"
    shows: stand-in
  - test: "internal/adapter/outbound/egress/dialer_internal_test.go#TestDialRefused"
    shows: stand-in
  - test: "internal/bootstrap/workload/dial_internal_test.go#TestLocalEgress"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/connect_test.go#TestStalledTunnels"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/connect_test.go#TestTunnelTargetsAndLimit"
    shows: stand-in
  - test: "internal/guest/capture/capture_test.go#TestRefusedDial"
    shows: stand-in
  - test: "internal/guest/capture/limit_test.go#TestOpenLimit"
    shows: stand-in
  - test: "internal/guest/capture/limit_test.go#TestRateLimit"
    shows: stand-in
  - test: "internal/guest/dns/server_test.go#TestNameCapacity"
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
  - file: internal/bootstrap/workload/dial.go
    names: [ConnectPublic, publicDial]
  - file: internal/adapter/inbound/guestconn/connect.go
    names: [connect, relay, maxTunnels, defaultWriteTimeout]
  - file: internal/guest/capture/capture.go
    names: [forward, relay, reset, dialTimeout]
  - file: internal/guest/capture/limit.go
    names: [Limit, maxOpen, maxPerSecond]
  - file: internal/guest/dns/table.go
    names: [Lookup, assign, maxNames]
  - file: internal/guest/dns/server.go
    names: [answer]
  - file: internal/bootstrap/workload/refusals.go
    names: [refusals, record, maxRefused]
  - file: internal/adapter/outbound/vmprovider/view.go
    names: [View]
---

# A workload can't reach a server on the network

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

A workload has no network card. Its programs connect through tunnels in the [connection to the guest](guest-connection-breaks.md), and the supervisor connects to the real server. That one can be down, or the computer can lose its network or its name server. afakt can also refuse the connection.

Each local workload has this way out. For requests to a model, there's [a page of its own](provider-unreachable.md).

## Effect

Downloads, tests, Git commands, and package installs in the workload fail. Severity is 2, because work stops until a person acts, without a loss.

## Cause

- **The server or the network is down,** or a name is wrong. The computer can also change to another network, or [sleep](mac-sleeps.md) for longer than the server keeps a connection open. Computers lose their network from time to time, so probability is 3, a guess, as for [the model provider](provider-unreachable.md).
- **afakt refuses the address,** because it isn't public, or because the Mac has an interface in its network.
- **A program passes a limit.** A workload can have 64 open connections, and open 64 new ones in any second.
- **The name server in the workload is full.** It has addresses for 65,534 names until the virtual machine stops.
- **Given-up connections use up the places.** If a program gives up on a server that accepted its connection and then never answers or closes it, that connection keeps one of the 64 places until the server closes it or the workload ends. Only a server that hangs causes this.

The tests in the repository reproduce failed and refused connections and the limits at `64f9ae427`, with stand-ins for the servers. A test of the guest's part alone showed the kept places: after 64 programs had sent a request to a silent stand-in and closed, the next connection still reset 30 seconds later. The code shows that the host waits without a limit too. A trial with a real guest on a Mac, with a VM image built from `079f5287e`, showed the reset for a name that doesn't exist and for a private address. Nobody has tried the limits with a real guest.

## Prevention

None.

## Detection

In the workload, a connection opens and then breaks, such as with `Recv failure: Connection reset by peer`. Without a reason from the guest, an unknown name looks like a refused address, or like a server that doesn't accept the connection. An unknown name even resolves in the workload first. Only a full name server differs: there, a lookup of a new name fails with `SERVFAIL`.

When an address rule or an internal name refuses a connection, the supervisor writes a warning line to its own log, with the rule name, target, protocol, and reason. Other failures, such as a name that doesn't resolve, also go to the supervisor's log. The guest still doesn't get a reason.

Each of these lines has `refused a connection of the guest`. Its reason has `egress destination denied` for a refusal by a rule or an internal name, and `no such host` for an unknown name. With an LLM profile, [`ID.model.log`](../../../manual/reference/commands/afakt/afakt-workload.1.md#files) has the other failures too, but no refusal by an address rule or an internal name. In any 10 minutes, each log gets a limited number of lines for these other failures. Neither has a connection that reset at one of the two limits in the guest.

## Handling

### What afakt does

The supervisor looks the name up and tries one address after the other, for at most 10 seconds in total. Then the program's connection resets. afakt doesn't try again, so that's up to the program. It doesn't end an idle connection. One that has data waiting and can't send it for 2 minutes, in either direction, is reset. A reset never looks like a complete answer. Other connections and commands go on, and names that have an address keep it.

For a refused address or internal name, the supervisor records the first refusal of each target under each rule in its log, before returning the refusal to the guest. Each rule keeps at most 1,000 targets. Target 1,001 logs one line saying that the rule's list is full.

### What to do

1. Run `afakt workload view --local ID` and read the `Log` row to find the supervisor's log. Search that file for `refused a connection of the guest` and read its `rule` field. Because `delete` and `run --rm` remove the supervisor's log, run the command again without `--rm` if you need to read it.
2. A line with a `rule` field means that afakt refused the address or the name. Use a public one. For `rule="private address"` on a private IPv4 device (RFC 1918) that this workload needs, run it again with `--allow-private ADDRESS:PORT`. No setting allows any other refused address. The Mac's own addresses remain refused with `rule="the host's own address"`.
3. When the log doesn't show a refusal rule, read the line's `reason`, such as `no such host`, and try that name and port on the Mac itself. A program that works there may be passing a limit in the workload: more than 64 connections at once, or more than 64 in a second.
4. If each new connection resets, or lookups of new names fail, make a new workload. `delete` removes the old one with its files, so [take your work out](../../../manual/guides/workloads/take-work-out.md) first.

### Not built yet

The plan still has a status of its own for a refused address in the guest connection, and a line for each connection that succeeds or ends. A name that a rule refuses would look like one that doesn't exist. Nobody has decided how afakt ends a connection that its program has given up.
