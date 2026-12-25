---
type: Fault
title: A guest's clock is wrong
description: The clock in a workload differs from the computer's, because afakt sets it only when the workload starts.
x-afakt-id: 01mamws916fn0t65e51dn6f3yq
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:05:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/prepare_darwin.go
    names: [prepare]
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [syncClock]
  - file: internal/adapter/supervisor/guest.go
    names: [syncClock]
  - file: internal/support/guestconn/credentials.go
    names: [selfSigned]
  - file: internal/adapter/inbound/llmproxy/ca.go
    names: [clockSkew, lifetime]
---

# A guest's clock is wrong

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 1 | 4 | 4 | Read in code | No |

afakt sets a guest's clock right after the guest has connected, and never again after the start. A guest that needs a second or longer for it gets the newer time once more. From then on, only the guest's kernel counts the time.

## Effect

Files, commits, and logs from the workload have the wrong time, which can confuse build tools. Severity is 1 while workloads have no network.

With a network, some connections would fail, but not all:

| Certificate or sign-in | With a clock that's behind |
| --- | --- |
| The connection between the supervisor and its guest | Works. Its certificates are valid from 1970 to 9999 |
| The model proxy in the supervisor | Works. Its certificates are valid from 24 hours before the start of the workload, for 10 years |
| A public website | Works, unless the site got its certificate after the time that the guest's clock shows |
| A request with a signature that has a time | Fails if the service allows only a small difference, such as 5 minutes |

## Cause

- **The Mac slept.** The guest's clock probably stands still during sleep. Nobody has tried this with afakt. [Another project](https://github.com/rderaison/bromure/issues/64) that uses the same framework from Apple measured it: after a sleep of 806 seconds, the guest was 804 seconds behind.
- **Someone corrected the Mac's clock** after the workload had started, or the Mac did it by itself.

Probability is 4, because laptops [sleep daily](mac-sleeps.md). From reading the code, afakt sets the clock only during the start. It also sends whole seconds, so a guest can start up to a second behind, plus the time that it took to set its clock.

A test at `34fcbfc18` checked both kinds of afakt's own certificates at other times, for the first two rows of the table. The other two rows say how certificates and signatures work in general.

A pause alone doesn't cause it. After another test froze the process of a real virtual machine for 25 seconds, that machine's clock still showed the right time.

## Prevention

For the two connections of afakt's own, the long validity of the certificates.

## Detection

None from afakt. In the workload, a program may say that a certificate isn't valid yet.

## Handling

### What afakt does

Nothing.

### What to do

Compare `afakt workload exec --local ID -- date -u` with `date -u` on the Mac. A program in the workload can't set the clock, because it doesn't have the right to. If the time matters, save your files and create a new workload.

### Not built yet

The plan is that the supervisor sets the clock at the start of each new session with the guest. That doesn't help after a sleep, because the session goes on. Nobody has decided how to correct the clock then.
