---
type: Fault
title: The computer's name servers don't answer a workload's lookups
description: The workload proxy can't get an answer about a name from any of the computer's name servers, so programs in the workload can't reach that name.
x-afakt-id: 01mb66ddqcezt8j25jjmv4yyen
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T14:00:00Z"
x-afakt-fault-step: resolve
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/adapters/lookups/lookups_internal_test.go#TestSilentNameServer"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/lookups/lookups_internal_test.go#TestTheNextServer"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/lookups/lookups_internal_test.go#TestHostileNameServer"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/nameservers_internal_test.go#TestTellNameServers"
    shows: stand-in
  - test: "internal/modules/workloads/internal/guest/dns/server_test.go#TestTheHostDoesNotAnswer"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/lookups/upstream.go
    names: [ask, askOne, exchange]
  - file: internal/modules/workloads/internal/adapters/lookups/lookups.go
    names: [lookup, resolve, timeLimit, line]
  - file: internal/modules/workloads/internal/adapters/lookups/answer.go
    names: [Answer]
  - file: internal/modules/workloads/internal/adapters/supervisor/nameservers.go
    names: [hostNameServers, tellNameServers]
  - file: internal/modules/workloads/internal/guest/dns/relay.go
    names: [Ask, askLimit]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# The computer's name servers don't answer a workload's lookups

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

For each name that a program in a workload [looks up](../architecture/workloads/network-egress.md#name-lookups), the [workload proxy](../../rfcs/0019-workload-trust-boundary/processes.md#who-does-what) queries the computer's name servers. This fault is when none of them gives an answer that it can use.

## Effect

A program can't look up a new name, or a name whose kept answer has ended, so it can't connect to it. An answer is good for its time to live, at least 30 seconds and at most an hour, and until then that name goes on working. Severity is 2, because work stops until the name servers answer again, without a loss.

## Cause

- **The name servers are down, or the computer has no path to them,** such as after a change to another network or to a virtual private network.
- **A server replies with an error,** such as `SERVFAIL` or `REFUSED`.
- **A server sends a message that the proxy can't use.**

Computers lose their network from time to time, so probability is 3, a guess, as for [a server that a workload can't reach](destination-unreachable.md). The tests in the repository reproduce a silent name server, a closed port, a computer without a name server, and hostile answers, with stand-ins, at `6ccd1fbd9`. Nobody has tried a silent name server with a real guest.

## Prevention

None. If one server doesn't answer, the proxy queries the next one, so one server that's down is harmless while another one works.

## Detection

The program in the workload gets `SERVFAIL` for the lookup, and reports it in its own words. In the supervisor's log, the proxy writes a warning with the name and the reason. That line has `no name server answered for the guest`, and after a server that never replied, the reason has `hear from the name server`. A boot gets at most 100 lines about names. After that, a lookup that fails isn't logged.

A name that doesn't exist, and a name that afakt refuses, get `NXDOMAIN` and not `SERVFAIL`.

## Handling

### What afakt does

The proxy queries one server after the other, at least twice in all, for at most 3.5 seconds. Then the program gets `SERVFAIL`. Should the proxy not reply at all, the guest's own resolver gives up after 4.5 seconds. Other lookups and open connections go on.

Every 5 seconds, the supervisor reads the computer's name servers, and it hands the proxy the new list after a change. The servers belong to the computer or its network, so afakt can't repair them.

### What to do

1. Look the same name up on the computer, outside the workload. If that fails too, fix the computer's network or name servers, while the workload goes on running.
2. Run the command in the workload again. A change of the computer's name servers reaches the proxy within 5 seconds.
3. If the name works on the computer and not in the workload, read the supervisor's log for the reason.

### Not built yet

The plan has [saved answers](../architecture/workloads/network-egress.md#saved-answers), so that a name goes on working for up to 5 minutes while the servers are down. It also has the proxy report this fault to the fault manager.
