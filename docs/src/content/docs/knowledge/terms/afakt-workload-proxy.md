---
type: Term
title: afakt-workload-proxy
x-afakt-id: 01majrkvr5fwva1zkc44c81fks
description: The process beside a workload supervisor that reads the guest and calls sites with the workload's credentials.
x-afakt-term-status: approved
tags: [programs, workloads]
x-afakt-synonyms:
  - label: workload proxy
    status: admitted
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-30"
---

afakt plans it as a trusted part of a workload, with access to the network and the values of the workload's entries in `credentials`. From the first version of brokered credentials on, it's to be [a process of its own](../rfcs/0019-workload-trust-boundary/processes.md#who-does-what), beside [`afakt-workload`](afakt-workload.md). A hostile guest attacks the program that reads its messages first. For that reason, a [later step](../rfcs/0019-workload-trust-boundary/steps.md#the-steps) puts this one in a sandbox without files or programs. Until then, a guest that takes over the proxy has the rights of the user's account. On Linux and macOS, the [new programs of RFC-0018](../rfcs/0018-module-layout/index.md) already have it, as `afakt-workload-proxy-next` beside `afakt-workload-next`. There, it has no sandbox. Its connection to the server isn't encrypted either. Those programs aren't the ones in use, where `afakt-workload` is still one process that reads the guest's messages itself. In the [supervision design](../engineering/architecture/workloads/supervision.md), the proxy gets the guest-proxy connection, the model endpoint, and the loop that starts and restarts containers.
