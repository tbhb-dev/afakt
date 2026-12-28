---
type: Asset
title: "Log of a workload's connections (AF10)"
sidebar:
  order: 10
description: "Which connections the guest of a workload with an LLM profile asked the supervisor for."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01manwjcmafdmbjx04qbc67xd3
x-afakt-label: AF10
x-afakt-asset-class: internal
x-afakt-values:
  - text: 10 MiB
    file: internal/adapter/supervisor/modellog.go
    code: "maxModelLog = 10 << 20"
  - text: 10 minutes
    file: internal/app/supervisor/dial.go
    code: "linePeriod = 10 * time.Minute"
  - text: 100 lines
    file: internal/app/supervisor/dial.go
    code: "maxLines   = 100"
  - text: 1 GB
    file: internal/adapter/outbound/vmprovider/launch.go
    code: "modelLogLimit = 1_000_000_000"
  - text: 4 KiB
    file: internal/adapter/outbound/vmprovider/launch.go
    code: "blockSize = 4 << 10"
x-afakt-relations:
  protected-by:
    - ../controls/one-kind-of-guest-request.md
---

# Log of a workload's connections (AF10)

Which connections the guest of a workload with an LLM profile asked the supervisor for, and why some failed. Not every refusal is here: those by an address rule and those of internal names are in the [supervisor log](supervisor-log.md), which `delete` removes. This log has the target and port of each connection to a public address too. If the server stops answering, each model request that fails for that reason also gets an entry. When the guest's own resolver refuses a name, the log doesn't show that. The guest chooses the names in it, so treat them as untrusted. The log escapes their line breaks and control characters. It has no requests, answers, or credentials.

| Class | Crosses |
| --- | --- |
| Internal | None |

## Location

`~/Library/Logs/dev.afakt/ID.model.log` on a Mac and `~/.local/state/afakt/ID.model.log` on Linux by default. If you set a custom data directory, it's next to the workload's folder there.

## When it's destroyed

`delete` keeps it, so that it's still there after an attack. Once the logs of deleted workloads have more than 1 GB together, the next `create` or `run` with an LLM profile removes the oldest of them. Each file counts at least 4 KiB. The log of a workload that still exists always stays.

## Controls

Only the user can open the file. It never grows past 10 MiB. In 10 minutes, connections to the model get at most 100 lines, and so do all others together. A guest that uses up those lines can hide what it tries next. The next line of the same kind has the number of connections without a line. If none follows, the log doesn't show that any are missing.

The guest can cause a connection entry only by asking for a connection ([C4](../controls/one-kind-of-guest-request.md)). Each model request that fails because the server stops answering also adds a line. These fault entries contain fixed messages and no text from the guest. They count toward the 10 MiB file limit and are outside the limit of 100 lines in 10 minutes.

A hostile workload can grow its own log. Once the user deletes the workload, that log counts toward the limit, and newer logs can push out the oldest logs of deleted workloads. The host controls removal. To keep a log for longer, copy it or keep its workload.
