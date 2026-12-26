---
type: Term
title: local workload
x-afakt-id: 01majrkvr6f12b6jve9xqq52j7
description: A workload that the afakt command manages directly on your own computer.
x-afakt-term-status: approved
tags: [workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

You ask for one with `--local`. It works without a worker, a Temporal service, and a database. The afakt server only passes on the model requests of a workload with an LLM profile, and downloads and checks afakt's private image. It works on macOS today, with commands to create, run, enter, list, view, and delete it, as the [`afakt workload`](../../manual/reference/commands/afakt/afakt-workload.1.md) page lists. [How local workloads work](../../manual/explanation/workloads/index.md) introduces its parts.
