---
type: Architecture
title: Activities of the Workload workflow
description: The server operations used for lifecycle changes and waits.
x-afakt-id: 01mb3j7r5yfg9bp7zbtpdr87xk
x-afakt-architecture-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-30T13:29:07Z"
tags: [afakt, workloads, workflows, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities of the Workload workflow

The [Workload workflow](index.md) uses server activities to read the workload and instance rows and carry out the lifecycle operations. The server checks the row again before it acts.

| Operation | What a retry does |
| --- | --- |
| Request a stop | Keeps the stop mark for the same instance |
| Request the next instance | Uses the same request key. The server refuses to create an instance while the previous one is open or during deletion |
| Finish deletion | Checks the worker's confirmations before it records termination |

A caller waiting for an instance's end uses `AwaitEnd`, an activity on the server that reads the instance row. It returns the recorded outcome once the server has the required output or records its loss. Room stays reserved until the server has also confirmed the end of the virtual machine. See [Waiting for a workload](../../launchers.md#start-a-workload-and-wait-for-it).

Each try of `AwaitEnd` waits up to 24 hours with a heartbeat every 10 seconds. Retries have no total limit and read the same row. They can finish even when the Workload workflow is missing.
