---
type: Threat Model
title: "Asset flows"
sidebar:
  order: 5
description: What a local workload handles, where each asset is stored and sent, and when afakt destroys it.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 5: Asset flows

This phase follows MAESTRO's asset flow analysis (playbook 06, phase 5). Zones (Z) and crossings (TB) come from [phase 4](04-trust-boundaries.md).

| ID | Asset | Class | Stored | Crosses | Destroyed | Controls |
| --- | --- | --- | --- | --- | --- | --- |
| AF1 | The user's own files and credentials on the Mac | Restricted | The user's account (Z3) | None. afakt doesn't send them to a guest | n/a | C8 removes the user's environment from the supervisor. `afakt` and the supervisor can still read the files |
| AF2 | Control key of a workload | Confidential | The workload's folder, and the supervisor's memory | TB4 | With the workload | C7 |
| AF3 | Workspace disk and scratch disk of a workload | Internal | The workload's folder, not encrypted by afakt | TB1 | With the workload. After a crash, the next `exec`, `shell`, or `delete` removes them | C3 |
| AF4 | Commands, input, and output | Internal | Guest memory and the scratch disk | TB2, TB3 | With the workload | C6 limits the size of each frame |
| AF5 | Guest kernel, system disk, and container image | Internal, integrity-critical | The registry, the image cache, and the workload's folder | TB5 | The workload's copy goes with it. The cache stays | C10 |
| AF6 | Supervisor log | Internal | `~/Library/Logs/dev.afakt/` or the workload's folder when the user selects a custom location | None | With the workload | The folder is private to the user (C7) |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
