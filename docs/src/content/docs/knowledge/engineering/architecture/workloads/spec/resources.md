---
type: Architecture
title: Workload resources
description: The size of a workload's virtual machine, the limits on its containers, and the sizes of its disks.
x-afakt-id: 01mb13taa7f8datyv284bvpe8b
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T14:38:37Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Resources, order: 5}
x-afakt-relations:
  describes:
    - ../../../../../../../requirements/command-line-tool/workload-commands/create-command/workload-size.yaml
    - ../../../../../../../requirements/supervisor/workload-fixed-size.yaml
    - ../../../security/controls/fixed-machine-size.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload resources

**The size of the virtual machine can't change while its instance runs.** The server sets the size before the [search for a worker](../scheduling.md#needs-of-a-workload), and another size [takes a new instance](../instances.md#effect-of-a-change). Defaults come from the server, and never from a worker. Because the host enforces it, a program in the guest can't exceed it. The machine can't grow. Machines in the warm pool boot before anybody knows the spec. A worker keeps some of each common size and set of images, and picks a matching one (proposed).

Limits on a container are different: the guest's own kernel applies them. They protect the main container from a sidecar that uses too much. Against a hostile guest they do nothing. `afakt workload update -c NAME` changes them while the container runs.

`resources.disks` sets the sizes of the `workspace`, `scratch`, and `home` disks. Each size is a power of two, from 2 GiB. Another value [rounds up](../vm-disks.md#sizes). As first defaults, afakt uses 32 GiB, 64 GiB, and 16 GiB. Nobody has measured yet whether the workspace and home disks fit. On the host, a disk takes up only the space of its data.
