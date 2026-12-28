---
type: Fault
title: afakt can't read the saved Codex sign-in
description: An agent's model requests fail because the secret of its LLM profile is an unreadable Codex sign-in.
x-afakt-id: 01mapxre2mfpevqnba07km09rz
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T15:39:00Z"
x-afakt-fault-step: load-secret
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
  - file: internal/adapter/outbound/secretprovider/codexlogin/codexlogin.go
    names: [Check]
---

# afakt can't read the saved Codex sign-in

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 1 | 2 | Reproduced | Stand in |

A `codex` LLM profile has a `codex-login` secret, whose value is Codex's file `auth.json`. The LLM gateway checks its format and takes `tokens.access_token` and `tokens.account_id` from it.

## Effect

Each model request of the agent gets status 403, and none reaches ChatGPT. Severity is 2, because work stops until a person replaces the secret.

## Cause

The stored file may contain damaged data. Probability is 1, a guess. A test with made-up values reproduces it.

## Prevention

The server checks the format and the access token's expiry before saving a Codex sign-in. It also requires a nonempty `tokens.id_token`, and it accepts `tokens.oauth_provenance` only when absent, `null`, or an object whose `issuer` is absent, empty, `https://auth.openai.com`, or `https://auth.openai.com/`, and whose `client_id` is absent, empty, or `app_EMoamEEZ73f0CkXaXp7hrann`.

## Detection

Codex shows `secret-needs-rotation`, the profile's name, and `its secret is broken`. The server's log has a line `model request` with the status 403 and the reason `secret-needs-rotation`. Neither has any part of the secret.

## Handling

### What afakt does

It refuses the request, and the state of the profile stays the same.

### What to do

[Import a fresh Codex sign-in](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server). Then point the profile to the new secret.

### Not built yet

afakt can't repair a damaged sign-in.
