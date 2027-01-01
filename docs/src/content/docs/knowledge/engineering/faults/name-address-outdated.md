---
type: Fault
title: A workload connects to an address that a name no longer has
description: The workload proxy still has the addresses of an earlier lookup, so a connection by name goes to the old place until the kept answer ends.
x-afakt-id: 01mb66ddref7e9qfmhg62vpewg
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T14:00:00Z"
x-afakt-fault-step: connect
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/modules/workloads/internal/adapters/lookups/lookups_internal_test.go#TestKeptAnswersEnd"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/lookups/lookups.go
    names: [lookup, keep, SetServers, minKept, maxKept, LookupNetIP]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# A workload connects to an address that a name no longer has

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 2 | 2 | 4 | Read in code | Stand in |

The [workload proxy](../../rfcs/0019-workload-trust-boundary/processes.md#who-does-what) keeps the real addresses of each name that a workload [looks up](../architecture/workloads/network-egress.md#name-lookups), and connects to those. The name can get other addresses in the meantime.

## Effect

Connections by that name fail, or reach the old server, until the kept answer ends. A new lookup in the workload doesn't help, because it gets the kept answer too. Severity is 2, because work waits, at most an hour, without a loss.

## Cause

- **The computer changes to another network or connects to a virtual private network,** and the name has another address there. The proxy gets the new name servers, but it doesn't drop the addresses that it got from the old ones.
- **The service behind the name moves** before the answer's time to live is over. The proxy keeps an answer for at least 30 seconds, also one with a shorter time to live.

The probability is a guess. The behavior after a change of network comes from reading the code. The test shows when a kept answer ends, and not what a program sees then.

## Prevention

The proxy keeps an answer for at most an hour.

## Detection

None. afakt doesn't notice. A person sees that a name works on the computer, while connections to it from the workload break.

## Handling

### What afakt does

Nothing until the kept answer ends. Then the proxy asks again, and checks the new addresses as it did the first ones.

### What to do

1. Wait until the answer's time to live is over, at most an hour.
2. If you can't wait, make a new workload, which starts without kept answers. `delete` removes the old one with its files, so [take your work out](../../../manual/guides/workloads/take-work-out.md) first.

### Not built yet

Nobody has decided whether a change of the computer's name servers drops the kept answers.
