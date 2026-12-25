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
  - file: internal/adapter/outbound/llmupstream/client.go
    names: [connect]
  - file: internal/app/llmgateway/stream.go
    names: [providerHosts]
  - file: internal/bootstrap/server/models.go
    names: [dialPublic]
x-afakt-requirements:
  - id: only-the-placeholder
    text: The credential takes the place of the exact placeholder. The rest of what a program wrote doesn't change.
    evidence:
      - test: internal/app/llmgateway/request_test.go#TestRebuildKeepsTheHarnessLines
        shows: stand-in
      - test: internal/bootstrap/server/harness_internal_test.go#TestHarnessUnaltered
        shows: stand-in
  - id: account-of-the-credential
    text: A request with a Codex credential goes out with the account ID of that credential, whatever the program wrote.
    evidence:
      - test: internal/app/llmgateway/codex_test.go#TestRebuildAccount
        shows: stand-in
      - test: internal/bootstrap/server/codex_internal_test.go#TestCodexReachesChatGPT
        shows: stand-in
  - id: provider-certificate
    text: The gateway refuses a model provider without a valid certificate for its name.
    evidence:
      - test: internal/bootstrap/server/models_internal_test.go#TestHostileProvider
        shows: stand-in
  - id: public-address
    text: The gateway refuses a model provider at a private address.
    evidence:
      - test: internal/bootstrap/server/models_internal_test.go#TestRefusedAddress
        shows: stand-in
  - id: no-redirect
    text: The gateway doesn't follow a redirect.
    evidence:
      - test: internal/bootstrap/server/harness_internal_test.go#TestHarnessUnaltered
        shows: stand-in
  - id: not-in-own-text
    text: The credential isn't in the server's own errors or its log.
    evidence:
      - test: internal/bootstrap/server/models_internal_test.go#TestHostileProvider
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

Model requests go to a fixed host for the profile's provider. `agy` requests go to `daily-cloudcode-pa.googleapis.com`, with `www.googleapis.com` for the exact user info path. Before sending a request, the gateway checks the provider's certificate and refuses private addresses.

When a sign-in needs renewal, the server runs the installed `agy` in a private temporary home. `agy` sets up its Google connections. On a Mac, the server requires Google's signature on the tool. One renewal per secret can run under the database lock. After saving the replacement, the server removes the temporary home. Workloads get only the placeholder.

## Requirements

| What must be true | Tests |
| --- | --- |
| The credential takes the place of the exact placeholder. The rest of what a program wrote doesn't change. | `TestRebuildKeepsTheHarnessLines`, `TestHarnessUnaltered` |
| A request with a Codex credential goes out with the account ID of that credential, whatever the program wrote. | `TestRebuildAccount`, `TestCodexReachesChatGPT` |
| The gateway refuses a model provider without a valid certificate for its name. | `TestHostileProvider` |
| The gateway refuses a model provider at a private address. | `TestRefusedAddress` |
| The gateway doesn't follow a redirect. | `TestHarnessUnaltered` |
| The credential isn't in the server's own errors or its log. | `TestHostileProvider`, `TestModelRequests` |
| A connection to the provider never serves more than one workload. | `TestConnectionReuse` |

## Limits

- The server doesn't search the provider's answers. If one quoted the credential, the workload would see it ([A7](../assumptions/provider-keeps-the-credential.md)).
- The credential works for whatever the provider lets it do, because the server passes on every request. With Codex, that's whatever ChatGPT accepts from this sign-in.
- A request with another credential also goes to the provider, unchanged ([R8](../threats/data-sent-out-by-a-guest.md)).

## Source files

`swapPlaceholder` in [`claudecode.go`](../../../../../../../../internal/app/llmgateway/claudecode.go) puts the credential into the request, and `setAccount` in [`codex.go`](../../../../../../../../internal/app/llmgateway/codex.go) sets the account. `connect` in [`client.go`](../../../../../../../../internal/adapter/outbound/llmupstream/client.go) checks the provider's certificate, and `dialPublic` in [`models.go`](../../../../../../../../internal/bootstrap/server/models.go) checks the address.
