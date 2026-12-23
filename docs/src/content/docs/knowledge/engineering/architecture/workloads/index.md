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

## Pages

| Page | Covers |
| --- | --- |
| [Workload model](model.md) | The specification of a workload, and how its containers, volumes, and network fit together in one virtual machine. Defines the terms that the other workload pages use. |
| [Workload lifecycle](lifecycle.md) | The states of a workload, the commands and events that move it between them, how its lease ends it, how parking keeps its files, and what each step keeps or drops. |
| [Supervision](supervision.md) | The host processes behind a workload. Covers the supervisor and its proxy, their start and their end, a guest that stops answering, adoption after a restart, logs, and local workloads. |
| [Workload identity](identity.md) | The ID and hostname of a workload, its keys, how its guest and its supervisor authenticate, which identity a request gets, and who may use the workload. |
| [Containment](containment.md) | Limits for a workload with a fault or an attacker in it. Covers resource limits, rate limits, circuit breakers, a block of its network, and quarantine, which cuts it off and keeps the evidence. |
| [Add-ons](add-ons.md) | Named extras for the virtual machine of a workload, such as Docker, that a container can't bring itself. Covers the manifest, disks, services, start order, grants, and who may publish and use one. |
| [VM init](vm-init.md) | How the guest starts its programs, restarts them, and saves its disks before it stops. |
| [VM images](vm-images.md) | What a virtual machine boots from, and how afakt builds, signs, tests, publishes, and updates it. |
| [VM disks](vm-disks.md) | The disks of a virtual machine, how afakt makes and attaches them, their sizes, and the format of a parked disk. |
| [VM hardening](vm-hardening.md) | How afakt limits the damage when a guest takes over a process on the host, on macOS, Linux, and Windows. |
| [VM control API](vm-control-api.md) | The connection between the host and the guest, its calls, streams, and limits, and what happens when it breaks. |
| [Container images](container-images.md) | The images that containers start from. Covers the images that afakt makes, a project's own, harnesses, the way from a registry to a container, and trusted certificates. |
| [Container init](container-init.md) | The first process in each container. Covers how it starts tasks and ends them, its socket, signals, output, and what happens when it fails. |
| [Container filesystem](container-filesystem.md) | Where the files of a container come from. Covers each path and its disk, the read-only root, temporary files, the home folder, volumes, and full disks. |
| [Container hardening](container-hardening.md) | The limits around programs in a container. Covers namespaces, capabilities, the system call filter, users, and the Landlock rules for files and ports, and the gaps in them. |
| [Security presets](security-presets.md) | Named sets of security settings for containers. Covers each setting in strict, standard, and privileged, how a spec changes single ones, and who may use which preset. |
| [Command execution](command-execution.md) | How commands run in a workload. Covers exec, shell, attach, logs, and debug, the path to the container, replay of output, disconnects, exit codes, and limits. |
| [Network egress](network-egress.md) | How traffic leaves a workload that has no network card. Covers capture in the guest, name lookups, the way to the host, the addresses that afakt always refuses, limits, and failures. |
| [Network ingress](network-ingress.md) | How people reach a port in a workload that nobody can connect to directly. Covers finding ports, publications, the way in, forwards, previews in the browser, sharing, limits, and failures. |
| [Network policies](network-policies.md) | The rules that allow or refuse a connection of a workload. Covers the rule table, its Cedar form, what a rule about a process may do, where each decision happens, and how new rules get to a running workload. |
| [Network credentials](network-credentials.md) | How a workload uses models, forges, and other services without holding a secret. Covers the place of each secret, who adds it to a request and for which profile, and the gateway for models. |
| [Process identity](process-identity.md) | How afakt finds out which program in a workload opened a connection. Covers the capture in the guest's kernel, the evidence and its value, and the gaps. |
| [Virtual machines on macOS](macos-vmm.md) | How afakt runs a workload's virtual machine on a Mac with Apple's Virtualization framework, how it confines its own processes, and what the Mac needs. |
| [Virtual machines on Linux](linux-vmm.md) | How afakt runs a workload's virtual machine on Linux with `cloud-hypervisor` and without root, how it confines the processes, and what the host needs. |
| [Virtual machines on Windows](windows-vmm.md) | How afakt runs a workload's virtual machine on Windows with the Host Compute Service, which rights that takes now and later, and what the computer needs. |
| [The path of a command](command-path.md) | How afakt workload exec reaches a process in a local workload, through the control socket, vsock, and containerd, with the limits and the ways it fails. |

[The path of a command](command-path.md) describes the code on `main` and ends with the differences from the design. When you change that code, update the page in the same pull request.
