---
type: Term
title: workload container
x-afakt-id: 01majrkvr6f89v4ym9176ef00j
description: One of the containers in a workload guest, where the workload's commands run.
x-afakt-term-status: approved
tags: [workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

Commands run in it as tasks beside its first process. Today a workload has one, whose first process is the command from `create` or `run`, or `sleep infinity` without one. afakt plans main containers, init containers, and sidecars, with `catatonit` to hold open a container that has no command. See [container processes](../engineering/architecture/workloads/container-init.md).
