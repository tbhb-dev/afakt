---
type: Fault
title: A request with a credential breaks off
description: A long request with a credential, such as a clone or a push, ends partway.
x-afakt-id: 01mb28e1b0fc9rzmqr9j7ea4qq
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: forward-request
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/afaktworkloadproxy/module_internal_test.go#TestGitHubOutOfReach"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/githubapi/githubapi_test.go#TestAnotherCertificateGetsNoToken"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/inbound/llmproxy/proxy.go
  - file: internal/modules/workloads/internal/adapters/githubapi/githubapi.go
    names: [New, cause]
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# A request with a credential breaks off

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

The server [forwards each request with a credential](../../rfcs/0009-credential-brokering/requests.md), so a clone or a push goes through it. The connection can end partway.

## Effect

Git fails the clone, the fetch, or the push. Severity is 2, because work stops or gets much slower until somebody tries again, without loss.

## Cause

The server or its connection to the workload goes down, or the site's connection breaks. A limit of the request can end it too.

For `api.github.com`, the workload proxy calls the site itself. A name that doesn't resolve or a certificate that doesn't pass ends the request, as a site that's down does. At `53e98a588`, tests with a stand-in for GitHub cover a down site. They also cover a wrong certificate. No supervisor starts that proxy yet.

The probability is a guess.

## Prevention

None.

## Detection

A program that calls `api.github.com` gets `502` with `afakt: the request to api.github.com failed`, and the proxy logs `a request to GitHub's API failed` with the reason. For other requests, afakt has no report yet. A later one gets `503` while the server is down.

## Handling

### What afakt does

For `api.github.com`, the program gets an error, and the proxy doesn't try again. The rest isn't built yet.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan lets the program try again. Requests without a matching entry go on.
