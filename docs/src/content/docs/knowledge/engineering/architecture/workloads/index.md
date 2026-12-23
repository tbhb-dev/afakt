---
type: Index
title: Workload architecture
description: How afakt runs workloads, as planned and as built today, for people and agents who change the code.
status: draft
updated: "2026-12-22"
tags: [afakt, workloads, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload architecture

These pages describe how afakt runs workloads: the design we're building toward, and how the code on `main` works today. They're for people and agents who change that code. If you only want to use workloads, start with [How local workloads work](../../../../explanation/workloads/index.md).

## How far along a page is

Each design page shows its status at the top:

| Status | Meaning |
| --- | --- |
| In progress | Some decisions are still open. Don't build from it |
| Draft | The design is settled, but the code doesn't match it yet |
| Approved | A review accepted the page, and the code matches it |
| Retired | The page no longer applies. It stays so that old links work |

## The design

### Basics

| Page | Covers |
| --- | --- |
| [Workload model](model.md) | What a workload is, what its spec says, and how its containers, volumes, and network fit together |
| [Workload lifecycle](lifecycle.md) | The states of a workload, what moves it between them, its lease, and how parking keeps its files |
| [Supervision](supervision.md) | The host processes behind a workload, and what happens when one of them or the guest stops |
| [Workload identity](identity.md) | The ID and the keys of a workload, how its parts authenticate, and who may use it |
| [Containment](containment.md) | The limits on a workload, how quarantine cuts it off, and what happens afterwards |
| [Add-ons](add-ons.md) | Extras for the virtual machine that a container can't bring along, such as Docker |

### VM

| Page | Covers |
| --- | --- |
| [VM init](vm-init.md) | How the guest starts, and what runs in it before the first container |
| [VM images](vm-images.md) | What the guest image contains, and how afakt builds, signs, and updates it |
| [VM disks](vm-disks.md) | The disks of a workload, their sizes, and what each one keeps |
| [VM hardening](vm-hardening.md) | How the host stays safe when the guest is hostile |
| [VM control API](vm-control-api.md) | The calls between the host and the guest, and the connection that carries them |

### Container

| Page | Covers |
| --- | --- |
| [Container images](container-images.md) | How a workload gets its container images, and how they reach the guest |
| [Container init](container-init.md) | The first process in the container, and how it starts and ends the others |
| [Container filesystem](container-filesystem.md) | The folders a container sees, and which of them it can write to |
| [Container hardening](container-hardening.md) | The limits on what a process in the container can do to the guest |
| [Security presets](security-presets.md) | Named sets of container permissions, and how a workload chooses one |
| [Command execution](command-execution.md) | How afakt runs a command in a container, with its input, output, and exit status |

### Network

| Page | Covers |
| --- | --- |
| [Network egress](network-egress.md) | How traffic leaves a workload, and where afakt checks it |
| [Network ingress](network-ingress.md) | How traffic from outside reaches a port in a workload |
| [Network policies](network-policies.md) | The rules that allow or refuse a connection, and who can change them |
| [Network credentials](network-credentials.md) | How a workload uses a service that needs a secret without holding the secret |
| [Process identity](process-identity.md) | How afakt knows which process in a workload opened a connection |

### Systems

| Page | Covers |
| --- | --- |
| [Virtual machines on macOS](macos-vmm.md) | How afakt runs the VM of a workload on macOS |
| [Virtual machines on Linux](linux-vmm.md) | How afakt runs the VM of a workload on Linux |
| [Virtual machines on Windows](windows-vmm.md) | How afakt runs the VM of a workload on Windows |

## The code today

| Page | Covers |
| --- | --- |
| [The path of a command](command-path.md) | From `afakt workload exec` to a process in the container, and back |

Each of these pages ends with the differences from the design. When you change the code, update the page that covers it in the same pull request.
