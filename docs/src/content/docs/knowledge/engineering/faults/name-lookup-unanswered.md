---
type: Fault
title: The host doesn't answer a name lookup of the guest
description: A lookup that the host doesn't answer in time, or that finds the guest's queue or its IDs used up.
x-afakt-id: 01mb6mdr8ee649qdbyqt7qn5gw
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T18:17:27Z"
x-afakt-fault-step: connect
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/guest/dns/relay_test.go#TestRelayEndsTheWait"
    shows: stand-in
  - test: "internal/modules/workloads/internal/guest/dns/relay_test.go#TestRelayLimits"
    shows: stand-in
  - test: "internal/modules/workloads/internal/guest/dns/relay_test.go#TestRelayRefusesWithoutAFreeID"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/guest/dns/relay.go
    names: [Ask, reserve, maxPending, askLimit]
---

# The host doesn't answer a name lookup of the guest

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

The guest has a relay that passes the lookups of its programs to the host, on one stream that the host opens. The guest's DNS server doesn't pass queries to the relay yet.

## Effect

The lookup fails, and the program that asked can't connect by that name. Severity is 2, because work that needs new names stops until a person acts, without a loss.

## Cause

- **The host is slow or silent.** A lookup waits for at most 4.5 seconds.
- **Lookups pile up.** The guest holds 256 waiting lookups, and refuses the next one at once.
- **The host doesn't take the queries,** because it has no lookup stream open. The queue holds 256. A query stays there also after its wait has ended. Until the host takes some, the guest refuses each new lookup at once.
- **The IDs run out.** The guest gives a query's ID to another one only after the host has answered it. Because of this rule, a late answer goes to the query that it belongs to. If a host takes queries and never answers them, the 65,536 IDs run out, and the guest refuses every lookup until the virtual machine stops.

Tests with a stand-in for the host reproduce the time limit, both limits of 256, and the used-up IDs. The probability is a guess.

## Prevention

None.

## Detection

None. The relay returns an error to its caller, and doesn't write a log line.

## Handling

### What afakt does

The guest gives the lookup up, and doesn't try again. A full queue empties once the host takes queries. afakt can't free the ID of a query that the host never answers, because its answer could still come.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

No host opens the stream either. In the plan, a lookup that fails this way gets `SERVFAIL`.
