---
type: Fault
title: A guest's clock is wrong
description: The clock in a workload can differ from the computer's after sleep or a change to the host clock.
x-afakt-id: 01mamws916fn0t65e51dn6f3yq
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/supervisor/guesttest/save_test.go#TestWatchSyncsClockAfterSleep"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/save_test.go#TestWatchLogsClockRefusal"
    shows: stand-in
  - test: "internal/platform/spiffe/guestcheck/guestcheck_test.go#TestAWrongClock"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/adapter/supervisor/guest.go
    names: [syncClock]
  - file: internal/adapter/supervisor/save.go
    names: [Watch]
  - file: internal/support/guestconn/credentials.go
    names: [selfSigned]
  - file: internal/platform/spiffe/guestcheck/guestcheck.go
    names: [verify]
  - file: internal/adapter/inbound/llmproxy/ca.go
    names: [clockSkew, lifetime]
---

# A guest's clock is wrong

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Recover | 2 | 4 | 8, critical | Read in code | Stand in |

afakt sets the guest's clock at startup. While the workload runs, the supervisor can send the current time again when the host clock jumps.

## Effect

Files, commits, and logs from the workload have the wrong time, which can confuse build tools. Severity is 2, because work that needs a connection can also stop until the clock is right again, without a loss.

Some connections to public servers fail, but not all:

| Certificate or sign-in | With a clock that's behind |
| --- | --- |
| The connection between the supervisor and its guest | Works. In `afakt`, its certificates are valid from 1970 to 9999. In `afakt-next`, the guest takes the host certificate's own start as the time |
| The model proxy in the supervisor | Works. Its certificates are valid from 24 hours before the start of the workload, for 10 years |
| A public website | Works, unless the site got its certificate after the time that the guest's clock shows |
| A request with a signature that has a time | Fails if the service allows only a small difference, such as 5 minutes |

## Cause

- **The Mac slept.** The guest's clock probably stands still during sleep. Nobody has tried this with afakt. [Another project](https://github.com/rderaison/bromure/issues/64) that uses the same framework from Apple measured it: after a sleep of 806 seconds, the guest was 804 seconds behind.
- **Someone corrected the Mac's clock** after the workload had started, or the Mac did it by itself.

Probability is 4, because laptops [sleep daily](mac-sleeps.md). If a timestamp arrives late, the guest sets its clock to an earlier time than the host shows.

A test at `34fcbfc18` checked both kinds of afakt's own certificates at other times, for the first two rows of the table. The other two rows say how certificates and signatures work in general.

A pause alone doesn't cause it. After another test froze the process of a real virtual machine for 25 seconds, that machine's clock still showed the right time.

## Prevention

For the two connections of afakt's own, the long validity of the certificates. The guest of `afakt-next` doesn't use its clock for the check of its host.

## Detection

After a health answer, the supervisor compares how much the host's wall and monotonic clocks have advanced since the last sync. A difference of at least one second in either direction prompts a correction. In the workload, a program can refuse the certificate of a public site as not valid yet or expired. One that uses OpenSSL says `certificate is not yet valid` or `certificate has expired`, and one in Go says `certificate has expired or is not yet valid`.

If the guest refuses the time, the supervisor's log says `the guest refused its clock`, and then the reason, such as `settimeofday_failed`. `afakt workload view --local ID` shows where that log is.

## Handling

### What afakt does

An answered health check lets the supervisor send one `syncClock` request. It then waits five seconds before the next check. If the guest stops answering, the checks get farther apart. A failed or stale clock result leaves the correction due after the next answered check. If the guest refuses the time for a reason other than a timeout or `too_many_calls`, the supervisor logs one line for that episode rather than one line for each try.

The stand-in test simulates host clock changes and compares the time the guest applied with host time one virtual minute later.

### What to do

Compare `afakt workload exec --local ID -- date -u` with `date -u` on the Mac. If they differ, wait a minute and compare again. The supervisor corrects the clock by itself after the Mac's clock jumps, but it can take longer if the guest didn't answer for a while. Still wrong? Look for `the guest refused its clock` in the supervisor's log. A program in the workload can't set the clock, because it doesn't have the right to. If the time matters, save your files and create a new workload.

### Not built yet

Nothing.
