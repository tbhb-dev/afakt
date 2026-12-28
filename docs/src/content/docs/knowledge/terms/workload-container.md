---
type: Term
title: workload container
x-afakt-id: 01majrkvr6f89v4ym9176ef00j
description: A container that runs inside a workload guest.
x-afakt-term-status: approved
tags: [workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

Commands run in it as tasks beside its first process. Today a workload has one. Its first process is the command from `create` or `run`, behind the image's entry point if it has one. `run` with an image and no command uses the image's own. Without a command, `create` makes it `catatonit`, which holds the container open. afakt plans main containers, init containers, and sidecars. See [container processes](../engineering/architecture/workloads/container-init.md).
