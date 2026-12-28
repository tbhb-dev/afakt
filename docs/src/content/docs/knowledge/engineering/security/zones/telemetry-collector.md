---
type: Trust Zone
title: "Telemetry collector (Z8)"
sidebar:
  order: 8
description: "The OpenTelemetry collector that the user chose, if any."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01map2p80ef9xtvfkjwn2yvmvk
x-afakt-label: Z8

---

# Telemetry collector (Z8)

The OpenTelemetry collector that the user chose, if any.

| Trust |
| --- |
| External |

This zone exists only if the user sets `OTEL_EXPORTER_OTLP_ENDPOINT`. The collector can run on the same computer or anywhere else.

## Boundaries

- `afakt` to the telemetry collector ([TB11](../boundaries/command-to-telemetry-collector.md))
