---
type: Term
title: retention
x-afakt-id: 01mb24efzxe99swzh94a2ykzwg
description: How long afakt keeps stored data before it deletes it by age.
x-afakt-term-status: draft
tags: [workloads]
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-29"
---

Each kind of data has a time of its own, such as [saved memory](saved-memory.md), the disks of a finished [workload](workload.md), a [snapshot](workload-snapshot.md), or an output. The times are settings of the server, and `retention` in a workload's spec sets another one for its stored disks. Disks that their workload still needs stay. afakt doesn't delete by age yet, so files stay until somebody deletes them. See [deletion by age](../engineering/architecture/workloads/storage.md#deletion-by-age).
