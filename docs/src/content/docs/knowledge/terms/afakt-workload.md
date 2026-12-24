---
type: Term
title: afakt-workload
x-afakt-id: 01majrkvr5ebp974ptp1pr9mpb
description: The supervisor program, run once for each workload, that boots its virtual machine and stays beside it.
x-afakt-term-status: approved
tags: [programs, workloads]
x-afakt-synonyms:
  - label: workload supervisor
    status: admitted
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

Each workload has its own, so it keeps running after the `afakt` command that started it has exited, and it's meant to keep running through a worker restart too. Today it runs workloads on macOS only, and reads the guest's messages itself. afakt plans to leave that reading to [`afakt-workload-proxy`](afakt-workload-proxy.md), and to have this process open the supervisor connection to the server and check every network connection of the workload. See [supervision](../engineering/architecture/workloads/supervision.md).
