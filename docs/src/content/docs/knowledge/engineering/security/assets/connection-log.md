---
type: Asset
title: "Log of a workload's connections (AF10)"
sidebar:
  order: 10
description: "Which connections the programs in a workload with an LLM profile asked for."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01manwjcmafdmbjx04qbc67xd3
x-afakt-label: AF10
x-afakt-asset-class: internal
x-afakt-values:
  - text: 10 MiB
    file: internal/bootstrap/workload/log.go
    code: "maxModelLog = 10 << 20"
x-afakt-relations:
  protected-by:
    - ../controls/one-kind-of-guest-request.md
---

# Log of a workload's connections (AF10)

Which connections the programs in a workload with an LLM profile asked for, and why the supervisor refused some. The guest chooses the names in it, so treat them as untrusted. The log escapes line breaks and control characters in them. It has no requests, answers, or credentials.

| Class | Crosses |
| --- | --- |
| Internal | None |

## Location

`~/Library/Logs/dev.afakt/ID.model.log` by default. If you set a custom data directory, it's next to the workload's folder there.

## When it's destroyed

Never by afakt. `delete` keeps it, so that it's still there after an attack.

## Controls

Only the user can open the file. It never grows past 10 MiB. The guest can cause a line only with a request for a connection ([C4](../controls/one-kind-of-guest-request.md)).
