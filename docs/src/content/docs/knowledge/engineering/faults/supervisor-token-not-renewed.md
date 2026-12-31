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
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/supervisor/identity.go
    names: [Identity, Run, Access]
  - file: internal/modules/workloads/internal/adapters/supervisor/identityworker.go
    names: [askWorker, told]
---

# The supervisor can't renew its token

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Retry | 3 | 3 | 9, critical | Reproduced | Stand in |

A supervisor's token for the workload API lasts 15 minutes, and its proxy's tokens last 5. The supervisor renews them, as [RFC-0023](../../rfcs/0023-spiffe-identities/lifecycle.md#renewal) says. Nothing in afakt's programs starts this part yet.

## Effect

The workload's containers run on. Its model requests stop once the proxy's token has run out, and go on when the supervisor has a new one. Severity is 3, because an agent can give up in the meantime.

## Cause

- The server is away, answers with an error, or doesn't answer within 10 seconds.
- The server refuses the token. Its worker vouched for the supervisor more than 24 hours ago, or the token isn't one that the server accepts anymore.
- The token ran out, for example while the computer slept.

In the last two cases, only the worker can help. It has to be there, and reach the server.

The probability is a guess. A server restarts for each update, and a laptop sleeps daily.

## Prevention

The supervisor renews its token about halfway through its lifetime, and asks for the proxy's tokens before they run out.

## Detection

The supervisor writes a line that starts with `renew the workload's identity:` and says what failed, such as `the server didn't answer` or `the worker can't give a new token`. It never quotes a token or an answer. For a connection that fails, the line starts with `connect to the server:`, once for each outage.

## Handling

### What afakt does

It tries again after 1 second, and then after twice as long each time, up to 1 minute, each with a random part. These waits start over when the server or the worker connects again. They also do at the first refusal after a success. There's one exception. If the server has refused each request and no connection attempt has failed, a new connection to it doesn't count.

After a refusal, or when the token has run out, it asks its worker for a new one, and keeps the question open for each new worker. Once the server says that the instance has ended, it says `the instance has ended`. From then on it asks nobody and hands out nothing.

### What to do

Start the server or the worker again. Nobody has to sign in.

### Not built yet

A running supervisor doesn't use this yet. Its question also waits for the workers, which can't reply to it.
