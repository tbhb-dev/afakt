---
type: Term
title: afakt
x-afakt-id: 01majrkvr5f4grvnppbmrdqach
description: The executable that provides afakt's client commands and starts its server and worker.
x-afakt-term-status: approved
tags: [programs]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T01:45:22Z"
updated: "2026-12-24"
---

The [command page](../../manual/reference/commands/afakt/afakt.1.md) lists its commands. `afakt server start` starts the program [`afakt-server`](afakt-server.md) from the same folder. This executable still contains the worker, although each release also has it as a [program of its own](afakt-worker.md). The `afakt workload` commands don't use a server yet: they work with [`afakt-workload`](afakt-workload.md) on your own computer. The programs that run inside a virtual machine are part of the [VM image](../engineering/architecture/workloads/vm-images.md), not of this executable.
