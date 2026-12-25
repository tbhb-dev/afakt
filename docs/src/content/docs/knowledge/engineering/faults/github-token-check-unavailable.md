---
type: Fault
title: GitHub can't check a new token
description: The server can't confirm the account and scope of a new GitHub packages token.
x-afakt-id: 01mapc56yy5xzwc2d7pehzs0fp
x-afakt-fault-status: draft
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/secretprovider/githubpackages/provider_test.go#TestCheck"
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
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

To save a GitHub packages token, the server needs a usable answer from GitHub's user endpoint.

## Effect

The new secret doesn't exist. The person who tried to store it has to try again.

## Cause

GitHub can return a server error or send an answer that afakt can't read. Tests use a stand-in for both. Code inspection shows that the check also fails when the server can't connect to GitHub. Probability is 2 because we have no failure data.

## Prevention

The server contacts the GitHub API directly over TLS and waits up to 30 seconds. It checks the response before saving.

## Detection

The request to create the secret gets `check-failed` with HTTP status 502. If afakt couldn't read the end date, the response says so.

## Handling

### What afakt does

The server stops creation before it writes a value or a record. The name remains available.

### What to do

Check that the server can reach `api.github.com` without a proxy. Try again when GitHub is available. If GitHub's answer has an unreadable end date, report that error to afakt's maintainer without sharing the token.

### Not built yet

afakt doesn't retry the check.
