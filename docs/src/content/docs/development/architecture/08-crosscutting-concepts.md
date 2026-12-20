---
description: Concepts that apply across afakt's building blocks.
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:18b0c27e4852f616
    at: "2026-12-18T00:53:45Z"
status: draft
updated: "2026-12-18"
tags: [afakt, architecture]
title: Cross-cutting concepts
type: Architecture Overview
---

# 8. Cross-cutting concepts

## Ports and adapters

The domain names what it needs as interfaces in `internal/domain/port`. Adapters in `internal/adapter` implement them, and `internal/bootstrap` chooses the implementations for each process. Contract suites such as `storetest` and `vmprovidertest` hold every implementation of a port to the same behavior.

## Configuration

`internal/config` resolves settings in this order: defaults, the system TOML file, the user TOML file, a TOML file committed to the repository, environment variables and flags. Unknown keys are rejected. See the [configuration standard](../standards/configuration.md).

## Network exposure

Every listener binds to loopback. Inside a guest, the relay accepts only loopback addresses, `DialPort` dials only `127.0.0.1`, and watching ports never grants access. `internal/app/workload` authorizes each port forward separately.

## Leases

A workload runs under a lease with a deadline. Heartbeats and extensions move the deadline, and an idle or expired lease ends the workload. Lease transitions live in `internal/domain/workload`.

## Records and events

The store keeps agent records as JSON bodies by kind. Each write also adds a row to the outbox, which is the record of events. The message bus only fans them out.

## Observability

Processes log JSON with `slog` to standard error. The server receives OTLP traces. See the [observability standard](../standards/observability.md).

## Errors

See the [errors and exit codes standard](../standards/errors-and-exit-codes.md).
