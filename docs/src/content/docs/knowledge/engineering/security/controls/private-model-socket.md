---
type: Security Control
title: "Private socket for model requests (C13)"
sidebar:
  order: 13
description: "Supervisors and the server exchange model requests over a socket, and each checks that the other one belongs to the same user."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-28"
x-afakt-id: 01manwjckne3z8xxhajnnkkwd6
x-afakt-label: C13
x-afakt-tested: automated
x-afakt-relations:
  mitigates:
    - ../threats/model-credential-misuse.md
x-afakt-code:
  - file: internal/adapter/outbound/llmlink/local.go
    names: [connect]
  - file: internal/driver/sockets/sockets.go
    names: [SameUser]
  - file: internal/adapter/inbound/supervisorlink/serve.go
    names: [Serve]
  - file: internal/adapter/inbound/supervisorlink/start.go
    names: [Start]
  - file: internal/bootstrap/server/server.go
    names: [modelOptions]
x-afakt-requirements:
  - id: supervisor-checks
    text: The supervisor sends nothing to a socket or server of another user, or through a folder that others can open.
    evidence:
      - test: internal/adapter/outbound/llmlink/local_internal_test.go#TestRefusedSockets
        shows: stand-in
      - test: internal/bootstrap/workload/workload_test.go#TestModelProxy
        shows: stand-in
  - id: server-checks
    text: The server closes a connection that isn't from its own user.
    evidence:
      - test: internal/adapter/inbound/supervisorlink/serve_test.go#TestOwn
        shows: stand-in
      - test: internal/adapter/inbound/supervisorlink/start_test.go#TestStartOwn
        shows: stand-in
---

# Private socket for model requests (C13)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R9](../threats/model-credential-misuse.md) | Yes |

## How it works

The server takes model requests on a Unix socket of its own, `link.sock`, in a folder that's private to the user. For each new connection, the supervisor checks the folder, the socket, and the user that the server runs as. The server checks the user on the other side, and closes the connection if it's somebody else.

## Requirements

| What must be true | Tests |
| --- | --- |
| The supervisor sends nothing to a socket or server of another user, or through a folder that others can open. | `TestRefusedSockets`, `TestModelProxy` |
| The server closes a connection that isn't from its own user. | `TestOwn`, `TestStartOwn` |

## Limits

- The check is about the user, not the program. Any program of the user's account can send model requests for any workload ID and any LLM profile.
- A worker with a name starts agents, one at a time, for whoever can connect to its Temporal service. That service has no sign-in, so another account on the computer can use the model through it ([R14](../threats/agent-runs-through-temporal.md)).
- `TestOwn` and `TestStartOwn` use a stand-in for the other user.

## Source files

`connect` in [`local.go`](../../../../../../../../internal/adapter/outbound/llmlink/local.go) has the supervisor's checks. `SameUser` in [`sockets.go`](../../../../../../../../internal/driver/sockets/sockets.go) has the other one, and `Serve` in [`serve.go`](../../../../../../../../internal/adapter/inbound/supervisorlink/serve.go) applies it.
