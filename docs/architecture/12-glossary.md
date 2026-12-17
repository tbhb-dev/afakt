---
description: The terms afakt's architecture uses.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
tags: [afakt, architecture]
title: Glossary
type: Architecture Overview
---

# 12. Glossary

| Term | Meaning |
| --- | --- |
| Agent | A coding agent harness that works on a repository inside a guest. |
| Launch | One request to run an agent, and the workflow that carries it out. |
| Workload | The resource a launch runs in. It has a guest, a workspace and a lease. |
| Sandbox container | Another name for the workload container. |
| Guest | The Linux microVM a workload runs in, with `afakt-guest-init` as PID 1. |
| VM provider | The adapter that starts and stops guests, behind `port.VMProvider`. |
| Lease | The time a workload may run, extended by heartbeats. |
| Workspace | The git checkout inside a guest that an agent works in. |
| Outbox | The store table that records events for fan-out. |
| Task queue | A named Temporal queue that workers poll: `hello`, `agents` or `compute`. |
| Draft | What a run produces for review, in place of a commit. |
