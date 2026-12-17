---
description: Concepts that apply across afakt's building blocks.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
tags: [afakt, architecture]
title: Cross-cutting concepts
type: Architecture Overview
---

# 8. Cross-cutting concepts

## Ports and adapters

The domain names what it needs as interfaces in `internal/domain/port`. Adapters in `internal/adapter` implement them, and `internal/bootstrap` chooses the implementations for each process. Contract suites such as `storetest` and `vmprovidertest` hold every implementation of a port to the same behavior.

## Configuration

`internal/config` resolves settings in this order: defaults, the system TOML file, the user TOML file, a TOML file committed to the repository, environment variables and flags. Unknown keys are rejected. See the [configuration standard](../reference/standards/configuration.md).

## Network exposure

Every listener binds to loopback. Inside a guest, the relay accepts only loopback addresses, `DialPort` dials only `127.0.0.1`, and watching ports never grants access. `app/workload` authorizes each port forward separately.

## Leases

A workload runs under a lease with a deadline. Heartbeats and extensions move the deadline, and an idle or expired lease ends the workload. Lease transitions live in `internal/domain/workload`.

## Records and events

The store keeps agent records as JSON bodies by kind. Each write also adds a row to the outbox, which is the record of events. The message bus only fans them out.

## Observability

Processes log JSON with `slog` to standard error. The server receives OTLP traces. See the [observability standard](../reference/standards/observability.md).

## Errors

See the [errors and exit codes standard](../reference/standards/errors-and-exit-codes.md).
