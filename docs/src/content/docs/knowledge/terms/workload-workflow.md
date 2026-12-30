---
type: Term
title: Workload workflow
x-afakt-id: 01mb3j3avdfx8a8tc7t84mz6b3
description: The workflow on the server that follows a workload from creation to deletion.
x-afakt-term-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-30T13:26:42Z"
tags: [workloads, deployment]
---

The server starts the [Workload workflow](../engineering/architecture/workloads/workflows/workload/index.md) with an ID derived from the workload's ID. It follows the lifecycle recorded in the database. The server's scheduler places instances, and the [worker](worker.md) gets its reservations and stops from the server.
