---
type: Security Control
title: "Credential stays in the server (C12)"
sidebar:
  order: 12
description: "The server puts the credential into a model request itself, and sends it only to the model provider."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-25"
x-afakt-id: 01manwjckjfp9tcfkjn7bx2pr9
x-afakt-label: C12
x-afakt-tested: automated
x-afakt-relations:
  satisfies:
    - ../guarantees/no-credentials.md
  mitigates:
    - ../threats/model-credential-misuse.md
x-afakt-code:
  - file: internal/app/llmgateway/claudecode.go
    names: [swapPlaceholder]
  - file: internal/app/llmgateway/codex.go
    names: [setAccount]
  - file: internal/app/llmgateway/agy.go
    names: [hostOf, agyCredential, checkExpiry]
  - file: internal/adapter/outbound/llmupstream/client.go
    names: [connect]
  - file: internal/adapter/outbound/llmupstream/options.go
    names: [Strict]
  - file: internal/app/llmgateway/stream.go
    names: [providerHosts]
  - file: internal/bootstrap/server/models.go
    names: [provider]
x-afakt-values:
  - text: 45 seconds
    file: internal/app/secrets/secrets.go
    code: "agyRenewalLimit = 45 * time.Second"
  - text: five minutes
    file: internal/app/secrets/secrets.go
    code: "codexRenewalLimit = 5 * time.Minute"
  - text: a minute
    file: internal/app/secrets/creator.go
    code: "run.retry = time.Now().Add(time.Minute)"
x-afakt-requirements:
  - id: only-the-placeholder
    text: The credential takes the place of the exact placeholder. The rest of what a program wrote doesn't change.
    evidence:
      - test: internal/app/llmgateway/request_test.go#TestRebuildKeepsTheHarnessLines
        shows: stand-in
      - test: internal/app/llmgateway/request_test.go#TestRebuildRecordedRequests
        shows: stand-in
      - test: internal/adapter/outbound/llmupstream/wire_test.go#TestRequestShapes
        shows: stand-in
  - id: account-of-the-credential
    text: A request with a Codex credential goes out with the account ID of that credential, whatever the program wrote.
    evidence:
      - test: internal/app/llmgateway/codex_test.go#TestRebuildAccount
        shows: stand-in
  - id: hosts-of-agy
    text: Of the requests with an `agy` profile, only the one for the account's details goes to another host of Google.
    evidence:
      - test: internal/app/llmgateway/agy_test.go#TestGatewayAgyHostSelection
        shows: stand-in
  - id: token-answer-placeholder
    text: The answer to `agy`'s token request has only the placeholder.
    evidence:
      - test: internal/bootstrap/server/agy_internal_test.go#TestAgyUnifiedMarkedTokenAndRenewal
        shows: stand-in
  - id: provider-certificate
    text: The server refuses a provider without a valid certificate for its name.
    evidence:
      - test: internal/adapter/outbound/llmupstream/forward_test.go#TestHostileProvider
        shows: stand-in
  - id: public-address
    text: The server refuses a provider at a private address.
    evidence:
      - test: internal/adapter/outbound/llmupstream/forward_test.go#TestStrictDial
        shows: stand-in
      - test: internal/bootstrap/server/models_internal_test.go#TestRefusedAddress
        shows: stand-in
  - id: no-redirect
    text: The server doesn't follow a redirect.
    evidence:
      - test: internal/adapter/outbound/llmupstream/wire_test.go#TestAnswerShapes
        shows: stand-in
  - id: not-in-own-text
    text: The credential isn't in the server's own errors or its log.
    evidence:
      - test: internal/adapter/outbound/llmupstream/forward_test.go#TestHostileProvider
        shows: stand-in
      - test: internal/bootstrap/server/models_internal_test.go#TestModelRequests
        shows: stand-in
  - id: separate-connections
    text: A connection to the provider never serves more than one workload.
    evidence:
      - test: internal/adapter/outbound/llmupstream/client_test.go#TestConnectionReuse
        shows: stand-in
---

# Credential stays in the server (C12)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G2](../guarantees/no-credentials.md) | [R9](../threats/model-credential-misuse.md) | Yes |

## How it works

Programs in a workload with an LLM profile have the word `placeholder` as their credential. Where a request has `Authorization: Bearer placeholder`, the server puts the credential there. For Codex, such a request gets the ID of the ChatGPT account too. Otherwise, it only changes the host name and the lines about the program's own connection.

A request goes to a fixed host for the profile's provider, whatever host it names:

- **Claude Code:** `api.anthropic.com`.
- **Codex:** `chatgpt.com`.
- **`agy`:** `daily-cloudcode-pa.googleapis.com`. A request for the path `/oauth2/v2/userinfo`, spelled like this, goes to `www.googleapis.com` instead.

Before the server sends anything there, it checks the provider's certificate and refuses a private address. The guest gets only the placeholder.

When an `agy` or a Codex sign-in needs renewal, the server runs the installed `agy` or `codex` in a private temporary home. The tool gets the whole sign-in with its refresh token, and sets up its own connections, `agy` to Google and `codex` to OpenAI. On a Mac, the server requires Google's signature on `agy`, and OpenAI's on `codex`. On Linux, it checks no signature.

`agy` gets at most 45 seconds, and `codex` at most five minutes, also after the request that waited has given up. The server removes the temporary home when the renewal ends. While it retries a save that failed, the home stays. The server admits only one renewal per secret while it holds the database lock, and after a failed one, it waits a minute. Workloads keep using the placeholder during renewal.

## Requirements

| What must be true | Tests |
| --- | --- |
| The credential takes the place of the exact placeholder. The rest of what a program wrote doesn't change. | `TestRebuildKeepsTheHarnessLines`, `TestRebuildRecordedRequests`, `TestRequestShapes` |
| A request with a Codex credential goes out with the account ID of that credential, whatever the program wrote. | `TestRebuildAccount` |
| Of the requests with an `agy` profile, only the one for the account's details goes to another host of Google. | `TestGatewayAgyHostSelection` |
| The answer to `agy`'s token request has only the placeholder. | `TestAgyUnifiedMarkedTokenAndRenewal` |
| The server refuses a provider without a valid certificate for its name. | `TestHostileProvider` |
| The server refuses a provider at a private address. | `TestStrictDial`, `TestRefusedAddress` |
| The server doesn't follow a redirect. | `TestAnswerShapes` |
| The credential isn't in the server's own errors or its log. | `TestHostileProvider`, `TestModelRequests` |
| A connection to the provider never serves more than one workload. | `TestConnectionReuse` |

## Limits

- The checks of the provider's certificate and address, and of redirects, are for the requests that the server sends. During a renewal, `agy` and `codex` make their own connections, and the server doesn't check them.
- The server doesn't search the provider's answers. If one quoted the credential, the workload would see it ([A7](../assumptions/provider-keeps-the-credential.md)).
- The credential works for whatever the provider lets it do, because the server passes on every request. With Codex, that's whatever ChatGPT accepts from this sign-in. With `agy`, it's whatever those two hosts accept.
- A request with another credential also goes to the provider, unchanged ([R8](../threats/data-sent-out-by-a-guest.md)).

## Source files

`swapPlaceholder` in [`claudecode.go`](../../../../../../../../internal/app/llmgateway/claudecode.go) puts the credential into the request, and `setAccount` in [`codex.go`](../../../../../../../../internal/app/llmgateway/codex.go) sets the account. In [`agy.go`](../../../../../../../../internal/app/llmgateway/agy.go), `hostOf` chooses between Google's hosts. `connect` in [`client.go`](../../../../../../../../internal/adapter/outbound/llmupstream/client.go) checks the provider's certificate, and `Strict` in [`options.go`](../../../../../../../../internal/adapter/outbound/llmupstream/options.go) refuses an address that the policy doesn't allow. `provider` in [`models.go`](../../../../../../../../internal/bootstrap/server/models.go) picks that policy.
