---
type: Fault
title: afakt can't read a value in GitHub's webhook
description: A signed webhook about a pull request has a value in another form than afakt expects, so it gets 422 and doesn't leave an event.
x-afakt-id: 01mb1weejcf84tancnr0rgqndv
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T21:55:00Z"
x-afakt-fault-step: translate
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: internal/adapter/inbound/webhook/github_test.go#TestGitHub
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/webhook/github.go
    names: [translate, undecoded]
---

# afakt can't read a value in GitHub's webhook

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

A `pull_request` webhook has a valid signature, but a value that the event needs is missing or has another form, or the body isn't JSON.

## Effect

The webhook gets 422 and doesn't leave an event. GitHub doesn't send it again by itself. If GitHub changed its format, each webhook about a pull request fails in the same way. Severity is 2, because these events stop until a person acts. afakt doesn't read the events yet, so people keep their work and results.

## Cause

GitHub changes the format of its webhooks, or afakt expects the wrong form. Nobody has seen this, so probability is 2, a guess. The test above reproduces it with made-up bodies.

## Prevention

None.

## Detection

The server logs the warning `refused webhooks` at most once a minute. Its `422` counts these webhooks since the last such warning, and `field` names the latest value in the wrong form, never with its value. After a warning, later refusals wait for the next refusal after a minute, so the warning can be late. GitHub's list of deliveries shows the status 422.

## Handling

### What afakt does

It refuses the webhook, and goes on.

### What to do

1. Look at the delivery in GitHub's list, and compare the field that the log names with [GitHub's description of the webhook](https://docs.github.com/en/webhooks/webhook-events-and-payloads#pull_request).
2. If GitHub changed the format, afakt needs a change. Once the server has it, [ask GitHub for the delivery again](https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks) within three days.

### Not built yet

The plan has an alarm when webhooks stop coming. It needs the integration service.
