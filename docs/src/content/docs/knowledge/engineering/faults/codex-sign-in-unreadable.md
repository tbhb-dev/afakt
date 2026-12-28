---
type: Fault
title: afakt can't read the saved Codex sign-in
description: An agent's model requests fail because the secret of its LLM profile is an unreadable Codex sign-in.
x-afakt-id: 01mapxre2mfpevqnba07km09rz
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T15:39:00Z"
x-afakt-fault-step: load-secret
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/llmgateway/codex_test.go#TestGatewayCodexRefusesTheFile"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/codex.go
    names: [credentialOf]
  - file: internal/domain/secret/codex.go
    names: [ParseCodexLogin]
  - file: internal/adapter/outbound/secretprovider/codexlogin/codexlogin.go
    names: [Check]
---

# afakt can't read the saved Codex sign-in

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 1 | 4, critical | Reproduced | Stand in |

A `codex` LLM profile has a `codex-login` secret, whose value is Codex's file `auth.json`. The LLM gateway checks its format and takes `tokens.access_token` and `tokens.account_id` from it.

## Effect

Each model request of the agent gets status 403, and none reaches ChatGPT. An agent that's at work then stops, and after `run --rm`, afakt removes the workload with its files. Severity is 4, because people can lose that work. A person also has to sign in to Codex again and replace the secret.

## Cause

A failing disk or another program can damage the saved value. Probability is 1, a guess, because the server checks each sign-in before saving it. The listed test reproduces the fault with made-up values.

## Prevention

The server saves a Codex sign-in only if it can read it and the access token hasn't expired. Nobody can skip that check.

## Detection

Codex gets a message with `secret-needs-rotation`, the profile's name, and `its secret is broken`. The server's log has a line `model request` with the status 403 and the reason `secret-needs-rotation`. Neither has any part of the secret.

An [expired access token](provider-refuses-secret.md) gives the same answer, but the state of the profile is then needs-rotation.

## Handling

### What afakt does

It refuses the request, and the state of the profile stays the same.

### What to do

[Import a fresh Codex sign-in](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server) under a new name. Leave out the last command there. It would create a profile, and you already have one. Then [point the profile to the new secret](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description).

### Not built yet

The plan has `afakt secret rotate`, which replaces the value and keeps both the name of the secret and the profile.
