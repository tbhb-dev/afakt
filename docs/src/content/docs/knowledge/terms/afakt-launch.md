---
type: Term
title: afakt-launch
x-afakt-id: 01majrkvr6efx945rm36057rc1
description: A Linux program that prepares a container command and replaces itself with it.
x-afakt-term-status: approved
tags: [programs, workloads]
x-afakt-synonyms:
  - label: launcher
    status: admitted
    note: Not the agent launcher, which is a workflow.
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

Today it's part of the VM image, and the commands of `afakt workload exec` and `shell` start through it without Landlock limits. A container's main process doesn't. afakt plans to start every main process and `exec` command through it, with Landlock limits where the settings have any, as [container processes](../engineering/architecture/workloads/container-init.md) describes. Its [command page](../../manual/reference/commands/afakt/afakt-launch.8.md) has the request it takes.
