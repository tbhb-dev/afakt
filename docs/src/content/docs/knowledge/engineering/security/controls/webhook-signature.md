---
type: Security Control
title: "Signature on each webhook (C19)"
sidebar:
  order: 19
description: "The server publishes an event only for a webhook that its secret signed, and keeps none of its free text."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb27y1dbf2k9e1m17w0c6kb4
x-afakt-label: C19
x-afakt-tested: automated
x-afakt-values:
  - text: 5 MiB
    file: internal/adapter/inbound/webhook/github.go
    code: "maxPayload = 5 << 20"
  - text: ten bodies
    file: internal/adapter/inbound/webhook/github.go
    code: "maxBodies = 10"
  - text: 100 signed webhooks
    file: internal/adapter/inbound/webhook/github.go
    code: "signedPerSecond = 100"
  - text: a minute
    file: internal/adapter/inbound/webhook/github.go
    code: "refusalLogTime = time.Minute"
  - text: 100 connections
    file: internal/adapter/inbound/httpapi/webhook.go
    code: "webhookConnections = 100"
  - text: 16 KiB
    file: internal/adapter/inbound/httpapi/webhook.go
    code: "webhookHeader     = 12 << 10"
  - text: 2 seconds
    file: internal/adapter/inbound/httpapi/webhook.go
    code: "webhookHeaderTime = 2 * time.Second"
  - text: 3 seconds
    file: internal/adapter/inbound/httpapi/webhook.go
    code: "webhookBodyTime   = 3 * time.Second"
x-afakt-relations:
  mitigates:
    - ../threats/forged-webhook.md
    - ../threats/webhook-flood.md
    - ../threats/strangers-text-in-a-webhook.md
    - ../threats/receiver-takeover.md
x-afakt-code:
  - file: internal/adapter/inbound/webhook/github.go
    names: [GitHub, serve, readSigned, translate, add]
  - file: internal/app/secrets/webhook.go
    names: [GrantWebhookCheck, Follow, Read, Value]
  - file: internal/adapter/inbound/httpapi/webhook.go
    names: [serveWebhooks, limitBodyTime]
x-afakt-requirements:
  - id: signed
    text: An event comes only from a body that the secret signed.
    evidence:
      - test: internal/bootstrap/server/server_internal_test.go#TestPullRequestWebhook
        shows: stand-in
      - test: internal/adapter/inbound/webhook/github_test.go#TestKeyReadOnce
        shows: stand-in
  - id: unsigned-unread
    text: A request gets 401, and the receiver doesn't read its body, if it has no signature or the server has no secret.
    evidence:
      - test: internal/adapter/inbound/webhook/github_test.go#TestGitHub
        shows: stand-in
      - test: internal/adapter/inbound/webhook/github_test.go#TestGitHubWithoutSecret
        shows: stand-in
  - id: body-size
    text: A body over 5 MiB gets 413 and publishes nothing.
    evidence:
      - test: internal/adapter/inbound/webhook/github_test.go#TestGitHub
        shows: stand-in
  - id: ten-places
    text: With ten bodies in memory, the next webhook gets 503, and the receiver doesn't read its body.
    evidence:
      - test: internal/adapter/inbound/webhook/limits_test.go#TestTenPlaces
        shows: stand-in
  - id: signed-rate
    text: A signed webhook above the rate gets 503 and publishes nothing, and unsigned ones don't use up the rate.
    evidence:
      - test: internal/adapter/inbound/webhook/limits_test.go#TestSignedRate
        shows: stand-in
  - id: refusals-logged
    text: Refused webhooks share one log line a minute at most, with a count of each status and nothing that a sender wrote.
    evidence:
      - test: internal/adapter/inbound/webhook/limits_test.go#TestRefusalsShareALine
        shows: stand-in
      - test: internal/adapter/inbound/webhook/limits_test.go#TestRefusalSequences
        shows: stand-in
  - id: identifiers-only
    text: An event has only identifiers, a commit's ID, and times, and no other text from the body.
    evidence:
      - test: internal/bootstrap/server/server_internal_test.go#TestPullRequestWebhook
        shows: stand-in
  - id: wrong-form
    text: A signed value in the wrong form gets 422, and the log has the field's name without the value.
    evidence:
      - test: internal/adapter/inbound/webhook/github_test.go#TestGitHub
        shows: stand-in
  - id: masked
    text: The secret prints only as a mask.
    evidence:
      - test: internal/app/secrets/webhook_test.go#TestWebhookKeyReads
        shows: stand-in
---

# Signature on each webhook (C19)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R14](../threats/forged-webhook.md), [R16](../threats/webhook-flood.md), [R17](../threats/strangers-text-in-a-webhook.md), [R19](../threats/receiver-takeover.md) | Yes |

## How it works

The receiver checks a request from the cheapest check to the dearest:

1. It refuses a request without a signature, and each request if the server has no [secret](../assets/webhook-secret.md), before it looks at the body or its size. It takes the secret once for each request, so an empty one never checks a signature.
2. It refuses a declared length over 5 MiB, without reading the body.
3. It keeps at most ten bodies in memory, and refuses the next request without reading its body.
4. It reads the body, up to 5 MiB, and compares its HMAC-SHA256 under the secret with `X-Hub-Signature-256` in constant time. A test checks the answers, but not the timing.
5. It takes at most 100 signed webhooks each second, with a burst of 100.

A refusal that leaves the body unread also closes the connection, and its answer leaves first. Before Go's HTTP server closes it, it can still read a rest of up to 256 KiB, which it throws away. Refused webhooks share one warning in the log, at most once a minute, with a count of each status and the latest value in the wrong form.

From a signed `pull_request` webhook, it decodes only the fields that the event needs. These are the numbers of the pull request and the repository, the ID of the head commit, and the time of the last change, each in the expected form. The time may be missing. An event's ID comes from the `X-GitHub-Delivery` header, which may have only letters, digits, and hyphens. Last, it adds the time of arrival and publishes the event to NATS. Any other signed event gets 204.

The route doesn't change any record in afakt's database. It writes the event and nothing else.

Its listener is separate, and takes at most 100 connections at once. Within 2 seconds, a header of up to 16 KiB has to arrive, followed by 3 seconds for the body.

## Requirements

| What must be true | Tests |
| --- | --- |
| An event comes only from a body that the secret signed. | `TestPullRequestWebhook`, `TestKeyReadOnce` |
| A request gets 401, and the receiver doesn't read its body, if it has no signature or the server has no secret. | `TestGitHub`, `TestGitHubWithoutSecret` |
| A body over 5 MiB gets 413 and publishes nothing. | `TestGitHub` |
| With ten bodies in memory, the next webhook gets 503, and the receiver doesn't read its body. | `TestTenPlaces` |
| A signed webhook above the rate gets 503 and publishes nothing, and unsigned ones don't use up the rate. | `TestSignedRate` |
| Refused webhooks share one log line a minute at most, with a count of each status and nothing that a sender wrote. | `TestRefusalsShareALine`, `TestRefusalSequences` |
| An event has only identifiers, a commit's ID, and times, and no other text from the body. | `TestPullRequestWebhook` |
| A signed value in the wrong form gets 422, and the log has the field's name without the value. | `TestGitHub` |
| The secret prints only as a mask. | `TestWebhookKeyReads` |

## Limits

- The signature covers the body alone. Somebody with a signed body can [send it again](../threats/repeated-webhook.md) under another delivery ID.
- The receiver doesn't check which repository a webhook is about.
- To check a signature, it has to read the whole body. A request with a made-up signature takes as much memory as a real one.
- Requests with a made-up signature can take all ten places, so that GitHub's webhooks get 503 ([R16](../threats/webhook-flood.md)).
- The log doesn't say who sent a refused webhook.
- Only the newest secret counts, so during a rotation, webhooks signed with the other one get 401.

## Source files

`GitHub`, `serve`, `readSigned`, and `translate` in [`github.go`](../../../../../../../../internal/adapter/inbound/webhook/github.go) check a webhook and make its event. `GrantWebhookCheck` and `Read` in [`webhook.go`](../../../../../../../../internal/app/secrets/webhook.go) read the secret from the store.
