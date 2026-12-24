---
type: Term
title: quarantine
x-afakt-id: 01mak23wg3eg28kv6aetescyfn
description: The isolation of a suspected hostile workload by pausing its virtual machine and cutting off its connections.
x-afakt-term-status: approved
tags: [network-policy, health]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [containment design](../engineering/architecture/workloads/containment.md#quarantine) keeps the isolation in force across restarts and revokes the launch's authority. It destroys the virtual machine at once if the pause fails, and otherwise after it has saved evidence, unless an operator or a policy chose to keep the machine paused. Only then can an operator lift it. Today, afakt can stop the virtual machine and remove its files when the operator deletes a workload.
