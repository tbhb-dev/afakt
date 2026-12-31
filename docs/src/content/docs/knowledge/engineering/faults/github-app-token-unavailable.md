---
type: Fault
title: afakt can't get a token from a GitHub App
description: The server can't get an installation token from GitHub for an instance of a workload.
x-afakt-id: 01mb28e1a6eevs56xecdz6v34e
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: request-token
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/secretprovider/githubpackages/provider.go
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# afakt can't get a token from a GitHub App

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Assumed | No |

For each instance, the server [requests an installation token](../../rfcs/0009-credential-brokering/rules.md#tokens-from-a-github-app) for an entry of the kind `githubAppInstallationToken`, or for a `gitPush` with a `github-app`. GitHub doesn't give it one.

## Effect

The entry has [a reason in place of its value](../../rfcs/0019-workload-trust-boundary/credentials.md#from-the-server-to-the-proxy). A matching request gets `403` or `503` with that reason, and the workload proxy doesn't send it on. The clone or the push that needs the token fails. Severity is 2, because work stops until GitHub answers or a person fixes the App, without loss.

## Cause

GitHub doesn't answer, or the App's key in the secret is wrong. The App may also have no installation at the repository's owner, or its installation lacks a permission that afakt requests.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The kind `githubAppInstallationToken` comes in [a later step](../../rfcs/0019-workload-trust-boundary/steps.md#the-steps), and `gitPush` waits for snapshots. Nobody has decided which reason and status the request gets, what the server records, or whether it tries again for a running instance.
