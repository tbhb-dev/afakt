---
type: Fault
title: The server has no secret for GitHub's webhooks
description: The server can't check signatures, so it refuses every webhook and no event arrives.
x-afakt-id: 01mb2xwed8eh89jg04entsvtty
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T07:33:00Z"
x-afakt-fault-step: load-secret
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: internal/bootstrap/server/server_internal_test.go#TestPullRequestWebhook
    shows: stand-in
  - test: internal/app/secrets/webhook_test.go#TestGrantWebhookCheck
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/secrets/webhook.go
    names: [GrantWebhookCheck, Read, Follow]
---

# The server has no secret for GitHub's webhooks

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

A server that listens for webhooks has no `github-webhook-secret` that it can use.

## Effect

Every webhook gets status 401 and doesn't leave an event. GitHub doesn't send it again by itself. Severity is 2, because these events stop until a person acts. afakt doesn't read the events yet, so people keep their work and results.

## Cause

- Nobody has stored a secret.
- The newest one has a state other than `ready` or `unchecked`, or is past an exact expiry. The server never takes an older one.
- The secret store doesn't open, doesn't answer within 30 seconds, or has lost the value.
- The server can't write the audit entry of the grant, or has lost the lock on its database.

The tests above reproduce this with a stand-in for the store. Nobody has tried it with a real keychain. Probability is 2, a guess.

## Prevention

The server reads the secret at its start and keeps it in memory, so a keychain that locks later doesn't stop webhooks.

## Detection

The server logs `the webhook receiver has no secret`, once for each read, with the reason. GitHub's list of deliveries shows the status 401. A wrong secret gives the same status without that line.

## Handling

### What afakt does

It starts and runs without the secret, and refuses every webhook. It doesn't try again by itself, because each try can open a window on a Mac. It reads again after a restart, and after it has stored a new secret.

### What to do

1. If the reason in the log is the keychain, [open it](keychain-locked.md), and restart the server.
2. Otherwise, [store a secret](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-github-webhook-secret-through-the-server) under a new name, and give GitHub's webhook the same one.
3. [Ask GitHub to send the refused webhooks again](https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks) within three days.

### Not built yet

The plan has an alarm when webhooks stop coming. It needs the integration service.
