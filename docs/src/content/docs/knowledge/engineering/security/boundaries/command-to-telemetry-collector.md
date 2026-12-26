---
type: Trust Boundary
title: "afakt to the telemetry collector (TB11)"
sidebar:
  order: 11
description: "Records of the calls to an image registry, if the user chose a collector."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01map2p80heaz8q4zfq2sp4wpf
x-afakt-label: TB11
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/telemetry-collector.md
  protected-by:
    - ../controls/telemetry-off-by-default.md
---

# afakt to the telemetry collector (TB11)

From [Z3](../zones/user-account.md) to [Z8](../zones/telemetry-collector.md).

## What crosses

Local `create` and `run` on a Mac send a record of each call to an image registry. They do that only with `OTEL_EXPORTER_OTLP_ENDPOINT` in their environment. A record has:

- the host name of the registry and its port, also of a private one
- the operation, the number of tries, and the times
- the result, with the kind of failure
- the version of `afakt`

When the command ends, it also sends the durations of these calls. Each has its operation and result. For a failed call, that includes the name of the fault, as in its record.

What the user puts into OpenTelemetry's own variables goes along, such as a token for the collector. What `afakt` itself adds doesn't include the name of the image, the workload's ID, its command, or the text of an error. The guest can't add anything, because `afakt` makes all these calls before the guest starts.

## What protects it

Without an address, `afakt` doesn't send records. Each record has a fixed set of fields ([C19](../controls/telemetry-off-by-default.md)). HTTPS protects the way there only if the address starts with `https` ([R13](../threats/telemetry-read-by-others.md)).

The server has [a variable of its own](../../../../manual/reference/commands/afakt/afakt-server-start.1.md#environment) for the traces of Temporal, which this model doesn't cover.
