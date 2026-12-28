---
type: Asset
title: "Supervisor log (AF6)"
sidebar:
  order: 6
description: "What a supervisor writes about its workload."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mafc4gsxe3qa73c295y63ztm
x-afakt-label: AF6
x-afakt-asset-class: internal
x-afakt-values:
  - text: 1,000 targets
    file: internal/app/supervisor/refusals.go
    code: "maxRefused = 1000"
  - text: 100 lines
    file: internal/app/supervisor/dial.go
    code: "maxLines   = 100"
  - text: 10 minutes
    file: internal/app/supervisor/dial.go
    code: "linePeriod = 10 * time.Minute"
  - text: 1 MiB
    file: internal/adapter/outbound/vmprovider/provider.go
    code: bootLog = 1 << 20
  - text: 2,048 bytes
    file: internal/driver/linux/cloudhypervisor/driver_linux.go
    code: "tailLimit    = 2048"
x-afakt-relations:
  protected-by:
    - ../controls/control-key.md
---

# Supervisor log (AF6)

Each supervisor logs how long the boot steps took and why its virtual machine ended. Its errors can have paths on the computer. If the guest says why it couldn't start the container, the log also quotes up to 256 characters of that text and escapes control characters. An image or a hostile guest chooses this text and the names below, so treat them as untrusted. afakt itself never writes the control key or the output of commands into the log.

On Linux, the log also quotes the guest's console if the hypervisor fails. The console file keeps only the first 1 MiB, and the log gets the last 2,048 bytes of that. Root in the guest chooses that text, which can contain a secret or the output of a command. Treat that text as untrusted too.

The log also shows connections of the guest that failed:

- **Refused by an address rule, or as an internal name:** the target with its port, and the rule. Each target gets one line, and each rule at most 1,000 targets. After that, the log says once that the rule's list is full. A guest that fills the list can hide which targets it tries next.
- **Not opened for another reason,** such as a server that doesn't answer: the target with its port, and the reason. The log gets at most 100 lines of this kind in 10 minutes. Requests to the model go into [a log of their own](connection-log.md). With an LLM profile, that one has these failures too.

The log doesn't show requests that the supervisor refuses before it looks at the target, because of their form or the limit of open connections.

| Class | Crosses |
| --- | --- |
| Internal | None |

## Location

`~/Library/Logs/dev.afakt/` on a Mac and `~/.local/state/afakt/` on Linux by default, or the workload's folder when you set a custom data directory.

## When it's destroyed

With the workload. After a crash, it stays until the user runs `delete`. If `run --rm` made the workload, that command deletes it while it still waits, and otherwise the next `run` does.

After a failed start, afakt deletes the workload and saves its log as `ID.failed.log` in the same folder, or in `local/` in a custom data directory. It has at most 1 MiB. afakt keeps the last 5 and deletes older ones at the next failed start. `delete` doesn't remove them.

## Controls

The folder is private to the user ([C7](../controls/control-key.md)).
