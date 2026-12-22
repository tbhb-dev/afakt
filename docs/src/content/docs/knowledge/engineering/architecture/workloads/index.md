---
type: Index
title: Workload architecture
description: How the code behind local workloads works today, for people and agents who change it.
status: draft
updated: "2026-12-22"
tags: [afakt, workloads, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload architecture

These pages say how the code behind local workloads works on `main` today. They're for people and agents who change it. If you only want to use workloads, start with [How local workloads work](../../../../explanation/workloads/index.md).

| Page | Covers |
| --- | --- |
| [The path of a command](command-path.md) | From `afakt workload exec` to a process in the container, and back |

The [planned architecture](../../../../development/architecture/index.md) describes where afakt is going. Each page here ends with the differences.

**When you change the code,** update the page that covers it in the same pull request. Each page lists its packages.
