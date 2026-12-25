---
type: Asset
title: "Supervisor log (AF6)"
sidebar:
  order: 6
description: "What a supervisor writes about its workload."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gsxe3qa73c295y63ztm
x-afakt-label: AF6
x-afakt-asset-class: internal
x-afakt-values:
  - text: 100 lines
    file: internal/bootstrap/workload/dial.go
    code: "maxLines   = 100"
  - text: 10 minutes
    file: internal/bootstrap/workload/dial.go
    code: "linePeriod = 10 * time.Minute"
  - text: 1 MiB
    file: internal/adapter/outbound/vmprovider/provider.go
    code: bootLog = 1 << 20
x-afakt-relations:
  protected-by:
    - ../controls/control-key.md
---

# Supervisor log (AF6)

Each supervisor logs how long the boot steps took and why its virtual machine ended. Its errors can have paths on the Mac. If the guest says why it couldn't start the container, the log also quotes up to 256 characters of that text and escapes control characters. When the supervisor refuses a connection to anything but the model, or can't open it, it logs the name, the port, and the reason. An image or a hostile guest chooses these texts, so treat them as untrusted. Such connections get at most 100 lines in 10 minutes. The control key and the output of commands never go into the log.

| Class | Crosses |
| --- | --- |
| Internal | None |

## Location

`~/Library/Logs/dev.afakt/` by default, or the workload's folder when you set a custom data directory.

## When it's destroyed

With the workload. After a crash, it stays until the user runs `delete`. If `run --rm` made the workload, that command deletes it while it still waits, and otherwise the next `run` does.

After a failed start, afakt deletes the workload and saves its log as `ID.failed.log` in the same folder, or in `local/` in a custom data directory. It has at most 1 MiB. afakt keeps the last 5 and deletes older ones at the next failed start. `delete` doesn't remove them.

## Controls

The folder is private to the user ([C7](../controls/control-key.md)).
