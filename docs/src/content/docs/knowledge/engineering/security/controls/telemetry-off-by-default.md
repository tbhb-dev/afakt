---
type: Security Control
title: "Telemetry off by default (C13)"
sidebar:
  order: 13
description: "afakt sends telemetry only to an address that the user sets, in a fixed set of fields."
tags: [afakt, security, controls]
status: draft
updated: "2027-01-01"
x-afakt-id: 01map30h9ye54a93r7j3cnhb8j
x-afakt-label: C13
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/telemetry-read-by-others.md
x-afakt-code:
  - file: internal/support/telemetry/telemetry.go
    names: [New]
  - file: internal/support/faults/telemetry.go
    names: [start]
  - file: internal/platform/telemetry/telemetry.go
    names: [Start]
x-afakt-requirements:
  - id: off-without-address
    text: Without an address from the user, afakt doesn't connect to a collector.
    evidence:
      - test: internal/support/telemetry/telemetry_test.go#TestNoConnection
        shows: stand-in
  - id: off-with-broken-address
    text: With an address that isn't an HTTP or HTTPS URL, afakt doesn't connect to a collector.
    evidence:
      - test: internal/support/telemetry/telemetry_test.go#TestNoConnection
        shows: stand-in
  - id: no-error-text
    text: A record of a failed call has the name of the fault instead of the error's text.
    evidence:
      - test: internal/support/faults/telemetry_test.go#TestTelemetry
        shows: stand-in
  - id: no-image-name
    text: A record doesn't have the name of the image or the workload's ID.
    evidence: []
  - id: warning-without-address
    text: The warning about a collector that fails has neither its address nor the headers for it.
    evidence:
      - test: internal/platform/telemetry/telemetry_test.go#TestBrokenCollector
        shows: stand-in
---

# Telemetry off by default (C13)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R5](../threats/telemetry-read-by-others.md) | In part |

## How it works

`afakt` starts telemetry only if `OTEL_EXPORTER_OTLP_ENDPOINT` has an `http` or `https` URL. There's no default address, and a broken one turns telemetry off. Local `create` and `run` are the only commands that send records. `afakt-server-next` and `afakt-worker-next` read the same variable. A broken URL stops their start.

A record has a fixed set of fields. The user's input fills one of them, with the host name of the registry. [The boundary](../boundaries/command-to-telemetry-collector.md) lists them all.

## Requirements

| What must be true | Tests |
| --- | --- |
| Without an address from the user, afakt doesn't connect to a collector. | `TestNoConnection` |
| With an address that isn't an HTTP or HTTPS URL, afakt doesn't connect to a collector. | `TestNoConnection` |
| A record of a failed call has the name of the fault instead of the error's text. | `TestTelemetry` |
| A record doesn't have the name of the image or the workload's ID. | None |
| The warning about a collector that fails has neither its address nor the headers for it. | `TestBrokenCollector` |

## Limits

- `afakt` accepts `http` for any address, also with a token in `OTEL_EXPORTER_OTLP_HEADERS`.
- OpenTelemetry reads more variables by itself, and what they contain can go along. `OTEL_RESOURCE_ATTRIBUTES` is one of them. Others can change how much `afakt` sends.
- If a collector fails, `afakt` drops the records and says nothing. The server and worker drop them too, and warn once on standard error.

## Source files

`New` in [`telemetry.go`](../../../../../../../../internal/support/telemetry/telemetry.go) decides whether anything starts. `start` in the [`telemetry.go`](../../../../../../../../internal/support/faults/telemetry.go) of `faults` fills a record. For the server and worker, `Start` in their own [`telemetry.go`](../../../../../../../../internal/platform/telemetry/telemetry.go) decides and sends.
