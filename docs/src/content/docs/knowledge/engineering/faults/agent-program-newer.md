---
type: Fault
title: A new version of the agent's program sends other requests
description: The LLM gateway refuses requests that it doesn't know, so an updated agent can't work.
x-afakt-id: 01mam1k3z9f01rdp4pjezrra8e
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: request
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/llmgateway/request_test.go#TestRebuildRefuses"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/routes.go
    names: [claudeRoutes, allowed]
  - file: internal/app/llmgateway/claudecode.go
    names: [swapCredential, oauthBeta]
---

# A new version of the agent's program sends other requests

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

The LLM gateway accepts only the requests that Claude Code sends today. It compares the exact address, and looks for one entry in a header. A new version of the program can change either.

## Effect

The agent gets a refusal in place of an answer. If only a less important request changed, the agent may go on without it. Severity is 2, because work stops until someone goes back to the older version or updates afakt.

## Cause

The program's maker releases a version with a new address, another query, or another way to sign in. New versions come out often, so probability is 3, a guess. Reproduced at `8b067635d` with made-up requests. Claude Code 2.1.330 still worked at `00763aa28`, with a stand-in for the provider. `afakt server start` runs the LLM gateway on a Mac, but no workload uses it yet.

## Prevention

None. afakt doesn't check the version of the agent's program in a workload.

## Detection

The agent's program shows one of these errors, and the server's log has its code as the reason:

- `route-not-allowed: this route isn't allowed`
- `oauth-capability-missing: anthropic-beta doesn't have oauth-2025-04-20`
- `ambiguous-credential`, with a sentence about the `Authorization` field

The errors don't say that the version could be the reason, and the log leaves out the address of a refused request.

## Handling

### What afakt does

It refuses the request and doesn't send anything to the provider.

### What to do

Use an image with the version of the program that worked before. Otherwise update afakt, if a newer one knows the request.

### Not built yet

Nobody has decided how afakt finds out about a new version before people use it.
