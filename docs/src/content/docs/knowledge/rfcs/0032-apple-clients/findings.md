---
type: RFC Page
title: Virtualization in a sandboxed helper
description: Which process needs the virtualization entitlement and what the trial left out.
x-afakt-id: 01mb85skdzet0ay31eb4drkdy0
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T08:28:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [design-system, web-ui, deployment]
sidebar: {label: Findings, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Virtualization in a sandboxed helper

These trials used macOS 27.2 on Apple silicon. They test parts of the [charter](index.md) in isolation.

## A sandboxed job can start a virtual machine

`launchd` ran a temporary per-user job that started a helper with App Sandbox inheritance. In both runs the helper could read a test file in its parent's container but couldn't read one outside. Only the second parent had the virtualization entitlement.

| Helper | Result with either parent |
| --- | --- |
| Inherits the sandbox only | Virtualization.framework refused the configuration with error 2, missing entitlement |
| Also has `com.apple.security.virtualization` | Started and stopped a VM without a guest disk, using Apple's `VZEFIBootLoader` |

Both a command-line client and a separately sandboxed client exchanged a byte with the job over loopback. The job's private file remained unreadable to the sandboxed client. Anyone with access to the port could try the same exchange because the sample didn't authenticate callers.

These jobs used ad hoc signatures. The trial skipped registration through `SMAppService`, a Linux boot, and adoption after a worker restart.

Testing omitted the workload proxy and its [custom profile](../../engineering/architecture/workloads/macos-vmm.md). Starting this VM proves nothing about whether a sandboxed worker can meet the [confinement requirement](../../../../../requirements/supervisor/confined-reader.yaml).
