---
type: Host Guarantee
title: "No changes to other workloads (G4)"
sidebar:
  order: 4
description: "A guest can't change a file that another workload uses."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gspe1hbtshfnw8b1exm
x-afakt-label: G4
---

# No changes to other workloads (G4)

A guest can't change a file that another workload uses. This is true whatever the guest does, unless it takes over a process on the Mac.

## Upheld by

- One virtual machine for each workload ([C1](../../controls/one-machine-per-workload.md))
- Separate disks for each guest ([C3](../../controls/separate-disks.md))
