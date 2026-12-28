---
type: Term
title: auto-suspend delay
x-afakt-id: 01majrkvr6f15vkyjgc8yrh3qz
description: The time after a workload's last use before afakt suspends its workspace.
x-afakt-term-status: draft
tags: [workloads]
x-afakt-synonyms:
  - label: park delay
    status: deprecated
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-28"
---

The proposed default is 5 minutes, and a command from `exec` or `shell` counts as a use, as does an open editor. It applies to an exited workload of the type `empty`, or one whose creator asked for a suspend, as the agents layer does for each launch. It also applies to an idle one whose main container has `hold`, but not to other exited workloads or to local ones. Nobody has built it. [Workspace suspension](workspace-suspension.md) follows the delay. See [Suspend and resume](../engineering/architecture/workspaces/suspend-and-resume.md#auto-suspend-delay).
