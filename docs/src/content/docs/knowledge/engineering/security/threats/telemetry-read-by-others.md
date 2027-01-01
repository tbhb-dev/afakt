---
type: Threat
title: "Telemetry read by others (R5)"
sidebar:
  order: 5
description: "Somebody else gets the records that afakt sends to a collector, or the token for it."
tags: [afakt, security, threat-model]
status: draft
updated: "2027-01-01"
x-afakt-id: 01map30ha1fvdszb5e6p9kbstr
x-afakt-label: R5
x-afakt-threat-severity: low
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: low
x-afakt-layers: [L5]
x-afakt-asi: [T9]
x-afakt-relations:
  carried-out-by:
    - ../actors/network-reader.md
---

# Telemetry read by others (R5)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Unlikely` | Low | L5 | T9 | [TA4](../actors/network-reader.md) |

## Attack

This needs an address in `OTEL_EXPORTER_OTLP_ENDPOINT` that starts with `http://` and leads to another computer. Anyone on the network between the two can read the records, and the token for the collector.

## Controls

Telemetry is off by default, and a record of a call has a fixed set of fields ([C13](../controls/telemetry-off-by-default.md)).

## Residual

`afakt` accepts `http://` for any address. A certificate in OpenTelemetry's variables turns on encryption for such an address too. Use an `https://` address if the collector runs on another computer. The records of calls show which registries the user downloads from, and when. The log records of the server and worker show what they did, with IDs of workloads, and errors. Spans and metrics from the server add its agent launches, with their times, models, and the hosts of their repositories.
