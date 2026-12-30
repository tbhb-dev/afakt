---
type: Term
title: afakt-guest-agent
x-afakt-id: 01majrkvr5e09raq6zhpv0gkz2
description: The service in the workload guest that handles the host's requests and manages containers.
x-afakt-term-status: approved
tags: [programs, workloads]
x-afakt-synonyms:
  - label: guest agent
    status: admitted
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-30"
---

afakt plans to run it under [s6](s6.md), where it takes the guest's end of the [guest-supervisor connection](guest-supervisor-connection.md) and mounts the workspace. It also tells containerd which containers to create and delete. Nobody has built it. Today `afakt-guest-init` is the first process of the guest and does this work. The [VM control API](../engineering/architecture/workloads/vm-control-api.md) describes the planned calls.
