---
type: Fault
title: A site refuses a credential that afakt added
description: A request with a credential from a workload gets 401, because the site doesn't accept the secret.
x-afakt-id: 01mb28e19efqzt4zchy1kmy1fj
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: use-credential
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/afaktworkloadproxy/module_internal_test.go#TestTheSiteRefusesOrRedirects"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/inbound/llmproxy/proxy.go
  - file: internal/modules/workloads/internal/adapters/githubapi/githubapi.go
    names: [New]
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# A site refuses a credential that afakt added

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Reproduced | Stand in |

A program in a workload sends a request to an address that an entry of [`credentials`](../../rfcs/0009-credential-brokering/rules.md) covers. afakt adds the secret, and the site refuses it.

## Effect

The program gets the site's `401`, so a clone or a call fails. Severity is 2, because work stops until a person fixes the secret, without loss.

## Cause

Somebody typed the value wrong, or the site's token ran out or somebody revoked it. afakt has no way to check the value of an `http-basic` or `http-token` before a request uses it.

The workload proxy does this for `api.github.com`, with the token of a `githubPersonalAccessToken` entry. A test with a stand-in for GitHub, at `53e98a588`, shows that the program gets the site's `401`. The next supervisor starts the proxy after the server authorizes the claim.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. The design has the server record `SecretRefused` on the secret until a request with it succeeds.

## Handling

### What afakt does

The workload proxy passes the site's answer to the program unchanged, and doesn't notice the refusal. The rest isn't built yet.

### What to do

When a workload's GitHub request gets `401`, check that the secret selected in the start contains a valid GitHub token.

### Not built yet

The plan has the [`401` go to the program](../../rfcs/0009-credential-brokering/requests.md), and the server record it on the secret.
