---
type: Threat
title: "Telemetry read by others (R13)"
sidebar:
  order: 13
description: "Somebody else gets the records that afakt sends to a collector, or the token for it."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01map30ha1fvdszb5e6p9kbstr
x-afakt-label: R13
x-afakt-threat-severity: low
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: low
x-afakt-layers: [L5]
x-afakt-asi: [T9]
x-afakt-relations:
  carried-out-by:
    - ../actors/another-mac-account.md
---

# Telemetry read by others (R13)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Unlikely` | Low | L5 | T9 | [TA4](../actors/another-mac-account.md) |

## Attack

This needs an address in `OTEL_EXPORTER_OTLP_ENDPOINT` that starts with `http://`. If the collector runs on the same Mac, another account can listen on its port while it's down. It then gets the records and the token for the collector. On the way to another computer, anyone on the network can read them too.

## Controls

Telemetry is off by default, and a record has a fixed set of fields ([C19](../controls/telemetry-off-by-default.md)).

## Residual

With `http://`, `afakt` can't tell the user's collector from another program. A certificate in OpenTelemetry's variables turns on encryption for such an address too. Use an `https://` address if the collector needs a token. The records show which registries the user downloads from, and when.
