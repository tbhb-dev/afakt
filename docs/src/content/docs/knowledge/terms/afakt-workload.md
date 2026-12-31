---
type: Term
title: afakt-workload
x-afakt-id: 01majrkvr5ebp974ptp1pr9mpb
description: The host process that runs one workload's virtual machine and handles commands for it.
x-afakt-term-status: approved
tags: [programs, workloads]
x-afakt-synonyms:
  - label: workload supervisor
    status: admitted
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-30"
---

Each workload has its own, so it keeps running after the `afakt` command that started it has exited, and it's meant to keep running through a worker restart too. It runs workloads locally on macOS and Linux. As released, `afakt-workload` is one process, which reads the guest's messages itself. The [new programs of RFC-0018](../rfcs/0018-module-layout/index.md) already split that work between the supervisor and the proxy. Both run without a sandbox, and reach the server unencrypted. In the [approved design](../rfcs/0019-workload-trust-boundary/processes.md#who-does-what), this process controls the virtual machine. It gets each credential over the [supervisor-server connection](supervisor-server-connection.md) and passes it to [`afakt-workload-proxy`](afakt-workload-proxy.md). The proxy reads the guest, and checks and makes each network connection of the workload. Until the proxy gets its sandbox, this process still reads the guest's answers. See [supervision](../engineering/architecture/workloads/supervision.md).
