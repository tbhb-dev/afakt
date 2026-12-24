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

The [containment design](../engineering/architecture/workloads/containment.md#quarantine) keeps the isolation in force across restarts and revokes the launch's authority. It calls for destroying the virtual machine if the pause fails, or saving evidence when possible so an operator can decide whether to destroy it or lift the quarantine. Today, afakt can stop the virtual machine and remove its files when the operator deletes a workload.
