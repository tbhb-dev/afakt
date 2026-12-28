---
type: Fault
title: GitHub can't check a new token
description: The server can't confirm the account and scope of a new GitHub packages token.
x-afakt-id: 01mapctgv7fphvps585hn6mvz4
x-afakt-fault-status: approved
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-25T10:44:23Z"
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/secretprovider/githubpackages/provider_internal_test.go#TestCheck"
    shows: stand-in
  - test: "internal/app/secrets/creator_test.go#TestCreatorProviderFailures"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/secretprovider/githubpackages/provider.go
    names: [Check]
  - file: internal/adapter/outbound/secretprovider/githubpackages/account.go
    names: [readAccount]
---

# GitHub can't check a new token

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Read in code | Stand in |

To save a GitHub packages token, the server needs a usable answer from GitHub's user endpoint.

## Effect

The new secret doesn't exist. Without another checked token, the server can't check or download afakt's private image. `create` and `run` can't start a workload from it then, even if it's already in the cache. Severity is 2, because a person has to try again, without a loss.

## Cause

GitHub answers with an error, such as for a rate limit or an outage. Or afakt can't read the answer. Tests use a stand-in for both. The code shows that the check also fails when the server can't connect to GitHub. Services on the internet have outages from time to time, so probability is 3, a guess.

## Prevention

The server contacts the GitHub API directly over HTTPS and waits up to 30 seconds. It checks the response before saving.

## Detection

The request to create the secret gets `check-failed` with HTTP status 502. The message is `the server couldn't check the value` if the server can't connect to GitHub, or if GitHub answers with an error or sends too much. If afakt can't read the answer, it's `GitHub returned an unreadable account` or `GitHub's end date can't be read`. Failed checks of other secret types have the same code.

## Handling

### What afakt does

The server stops creation before it writes a value or a record. The name remains available.

### What to do

Check that the server can reach `api.github.com` without a proxy. Try again when GitHub is available. If the message still says that afakt can't read the account or the end date, report it to afakt's maintainer without sharing the token.

### Not built yet

afakt doesn't retry the check.
