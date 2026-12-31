---
type: Fault
title: The supervisor can't renew its token
description: The server is away or refuses a supervisor's token, and the workload's models stop until the supervisor has new tokens.
x-afakt-id: 01mb66arp8e63rfaxqvvs0198p
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T13:59:00Z"
x-afakt-fault-step: use-credential
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: retry
x-afakt-fault-severity: 3
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 9
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/adapters/supervisor/identity_internal_test.go#TestIdentityTriesAgainWithLongerWaits"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/identity_internal_test.go#TestIdentityStartsItsWaitsOver"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/identitynever_internal_test.go#TestIdentityGoesToItsWorkerAfterADay"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/identitynever_internal_test.go#TestIdentityDoesNotUseATokenThatRanOutInASleep"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/identitynever_internal_test.go#TestIdentityGivesNothingAfterTheEnd"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/live_renewal_internal_test.go#TestRenewalRunsADayAcrossRestarts"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/live_ends_internal_test.go#TestEndedInstanceStopsCredentialsAndVM"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/live_ends_internal_test.go#TestExpiredTokenEndsProxyAndMachineOnce"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/supervisor/live_ends_internal_test.go#TestStopNeverWaitsForOpenRenewal"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/supervisor/identity.go
    names: [Identity, Run, Access]
  - file: internal/modules/workloads/internal/adapters/supervisor/identityworker.go
    names: [askWorker, told]
  - file: internal/modules/workloads/internal/adapters/supervisor/renewal.go
    names: [runIdentity, noWorker, grantOf]
  - file: internal/modules/workloads/internal/adapters/supervisor/supervisor.go
    names: [Supervise, boot, serve]
  - file: internal/modules/workloads/internal/adapters/supervisor/session.go
    names: [follow, run, identityOver]
---

# The supervisor can't renew its token

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Retry | 3 | 3 | 9, critical | Reproduced | Stand in |

A supervisor's token for the workload API lasts 15 minutes, and its proxy's tokens last 5. A running supervisor in `afakt-workload-next` renews them, as [RFC-0023](../../rfcs/0023-spiffe-identities/lifecycle.md#renewal) says.

## Effect

While the supervisor's own token still works, the workload's containers run on, and renewal recovers once the server returns. When the server ends the instance or the supervisor's token fails renewal, the supervisor kills the proxy at once so credentials leave memory and ends the virtual machine without grace. It then records `instance-ended` or `token-expired` for the worker. Severity is 3, because an agent can give up in the meantime or lose work after a long outage.

## Cause

- The server is away, answers with an error, or doesn't answer within 10 seconds.
- The server refuses the token. Its worker vouched for the supervisor more than 24 hours ago, or the token isn't one that the server accepts anymore.
- The token ran out, for example while the computer slept.

In the last two cases, only the worker can help. It has to be there, and reach the server.

The probability is a guess. A server restarts for each update, and a laptop sleeps daily.

## Prevention

The supervisor renews its token about halfway through its lifetime, and asks for the proxy's tokens before they run out.

## Detection

The supervisor writes a line that starts with `renew the workload's identity:` and says what failed, such as `the server didn't answer` or `the supervisor's token ran out or was refused`. It never quotes a token or an answer. For a connection that fails, the line starts with `connect to the server:`, once for each outage. When the token runs out, the instance's end record holds `token-expired`.

## Handling

### What afakt does

Renewal retries start at 1 second. Each failed try doubles the wait up to 1 minute, minus a random part. A new connection to the server or a new worker connection resets these waits, and the first refusal after a success resets them too. A new connection doesn't reset them when the server refused every request and no dial failed.

When the token runs out or the server refuses it, the supervisor logs `the supervisor's token ran out or was refused` once. It kills the proxy at once and ends the virtual machine without grace, recording `token-expired`. If the server says that the instance has ended, the supervisor kills the proxy and destroys the virtual machine without grace. It records `instance-ended` and hands out no more tokens.

### What to do

Start the server again before the supervisor's token runs out. Nobody has to sign in. If the instance ended with `token-expired`, start a new workload.

### Not built yet

The worker doesn't handle the supervisor's reissue request over the control socket yet. An outage longer than the supervisor's token ends the instance instead of continuing. On Windows, `proxyproc` can't pass connected server sockets yet. The supervisor still renews its own token there without a proxy server link.
