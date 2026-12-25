---
type: Fault
title: afakt can't read the saved Codex sign-in
description: An agent's model requests fail, because the secret of its LLM profile isn't an auth.json of Codex with an access token and an account ID.
x-afakt-id: 01mapxre2mfpevqnba07km09rz
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T15:39:00Z"
x-afakt-fault-step: load-secret
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/llmgateway/codex_test.go#TestGatewayCodexRefusesTheFile"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/codex.go
    names: [credentialOf]
---

# afakt can't read the saved Codex sign-in

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 1 | 2 | Reproduced | Stand in |

A `codex` LLM profile has a `codex-login` secret, whose value is Codex's file `auth.json`. The LLM gateway takes `tokens.access_token` and `tokens.account_id` from it. This page covers a value that isn't JSON, or that lacks one of the two.

## Effect

Each model request of the agent gets status 403, and none reaches ChatGPT. Severity is 2, because work stops until a person replaces the secret.

## Cause

Somebody saved something else than a sign-in's `auth.json`, or a new version of Codex writes the file in another way. Probability is 1, a guess. afakt has no way to save a `codex-login` secret yet, which leaves this dormant until it does. A test with made-up values reproduces it.

## Prevention

None.

## Detection

Codex shows `secret-needs-rotation`, the profile's name, and `its secret is broken`. The server's log has a line `model request` with the status 403 and the reason `secret-needs-rotation`. Neither has any part of the secret.

## Handling

### What afakt does

It refuses the request, and the state of the profile stays the same.

### What to do

Sign in to Codex again for afakt, and point the profile to the new secret.

### Not built yet

The server can't save a Codex sign-in, and it doesn't check one when it saves it.
