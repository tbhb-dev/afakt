---
type: Host Guarantee
title: "Guest disks not mounted (G3)"
sidebar:
  order: 3
description: "The host never mounts or reads the file system on a disk that a guest wrote."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gspez0tcpwrx66nd7t6
x-afakt-label: G3
---

# Guest disks not mounted (G3)

The host never mounts or reads the file system on a disk that a guest wrote. This is true whatever the guest does, unless it takes over a process on the computer.

## Upheld by

- Separate disks for each guest ([C3](../controls/separate-disks.md))
