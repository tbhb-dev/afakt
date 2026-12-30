---
type: Index
title: Workload architecture
description: How afakt runs workloads, as planned and as built today, for people and agents who change the code.
status: draft
updated: "2026-12-24"
tags: [afakt, workloads, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload architecture

These pages describe how afakt runs workloads: the planned design, and how the code on `main` works today. They're for people and agents who change that code. If you only want to use workloads, start with [How local workloads work](../../../../manual/explanation/workloads/index.md).

The planned [workflows](workflows/index.md) that place and run a workload on the server's workers have pages of their own.

## How far along a page is

Each design page shows its status at the top:

| Status | Meaning |
| --- | --- |
| In progress | Some decisions are still open. Don't build from it |
| Draft | The design has no open decisions left, but the code doesn't match it yet |
| Approved | A review accepted the page, and the code matches it |
| Retired | The page no longer applies. It stays so that old links work |

In the sidebar, a ring marks each design page that's in progress or a draft.

## Pages

| Page | Covers |
| --- | --- |
| [Workload model](model.md) | How the containers of a workload share one virtual machine and its network. Also covers the status of a workload. Defines the terms that the other workload pages use. |
| [Workloads and instances](instances.md) | The lasting workload and the instance for each boot. Covers what survives, the template, spec and status, owners, starting and stopping, idle conversations, phases, what a change of each field does, and crashes. |
| [Storage](storage.md) | Which disk belongs to whom, how the server stores copies, and what afakt deletes by age. |
| [Snapshots](snapshots.md) | Copies of the lasting disks of a workload, how the next step of a workflow starts from one, and how the server and workflows get at a workload's files. |
| [Input and output](input-output.md) | How a workload gets parameters and files, how it hands back results and files, and how a workflow passes them on to the next workload. |
| [Kept files and saved memory](kept-files.md) | What kept disks and saved memory change for security, which files each boot takes fresh, and which rights a change adds. |
| [Trials for workloads and instances](instance-trials.md) | What nobody knows yet about resuming, disks, and restrictions, and what each unknown blocks. |
| [Trial: the guest serves HTTP/2](guest-serves-http-trial.md) | What a trial showed about a guest that opens the connection and is the HTTP/2 server on it. |
| [Workload spec](spec/index.md) | The document that says what one workload runs. Has an example and a list of the pages about the fields, rules, volumes, and resources. |
| [Workload lifecycle](lifecycle.md) | The commands and events that move a workload and its instances on, how the end of the command stops the virtual machine, how a lease ends an instance, how afakt deletes a workload, and what each step keeps or drops. |
| [Workload scheduling](scheduling.md) | How a workload gets its worker. Covers the needs in a spec, the list of workers, the waiting list, the choice, the reservation and its claim, the end of an instance, failures, and a comparison with Kubernetes. |
| [What workloads offer to launchers](launchers.md) | The operations for code that runs workloads for a purpose of its own, such as the agents layer. Covers starting and waiting from a workflow, content outside workflows, holds, and exclusive use. |
| [Supervision](supervision.md) | The host processes behind a workload. Covers the supervisor and its proxy, their start and their end, the drivers for each hypervisor, an unresponsive guest, adoption after a restart, logs, and local workloads. |
| [Workload identity](identity.md) | The ID and hostname of a workload, its keys, how its guest and its supervisor authenticate, which identity a request gets, who may use the workload, and the tests that cover it all. |
| [Containment](containment.md) | Limits for a workload with a fault or an attacker in it. Covers resource limits, rate limits, circuit breakers, a block of its network, and quarantine, which cuts it off and keeps forensic data. Also covers how to lift a quarantine, and what containment doesn't stop. |
| [Add-ons](add-ons.md) | Named extras for the virtual machine of a workload, such as Docker, that a container can't bring itself. Covers the manifest, disks, services, start order, grants, and who may publish and use one. |
| [VM init](vm-init.md) | How the guest starts and restarts its programs and how it saves its disks before it stops. |
| [VM images](vm-images.md) | What a virtual machine boots from, and how afakt builds, signs, tests, publishes, and updates it. |
| [VM disks](vm-disks.md) | The disks of a virtual machine, how afakt makes and attaches them, their sizes, workspace images, and the format of a saved disk. |
| [VM hardening](vm-hardening.md) | How afakt limits the damage when a guest takes over a process on the host, with a comparison of macOS, Linux, and Windows. |
| [VM control API](vm-control-api.md) | The connection between the host and the guest, its calls, streams, and limits, and what happens when it breaks. |
| [Container images](container-images.md) | The images that containers start from. Covers afakt's base images with the agents in them, private packages, a project's own images, the path from a registry to a container, and trusted certificates. |
| [Container processes](container-init.md) | What runs in a container. Covers the first process with and without a command, the launcher, commands from exec, signals, output, exit codes, and what an ended workload still offers. |
| [Container filesystem](container-filesystem.md) | Where the files of a container come from. Covers each path and its disk, the folders of a launch, the read-only root, temporary files, the home folder, volumes, and full disks. |
| [Container hardening](container-hardening.md) | The limits around programs in a container. Covers namespaces, capabilities, the system call filter, users, and the Landlock rules for files and ports, and the gaps in them. |
| [Security presets](security-presets.md) | Named sets of security settings for containers. Covers each setting in strict, standard, and privileged, how a spec changes single ones, who may use which preset, and development containers. |
| [Command execution](command-execution.md) | How commands run in a workload. Covers exec, shell, attach, logs, and debug, replay of output, disconnects, exit codes, and limits, and also `fs`, diff, stats, and top. |
| [Network egress](network-egress.md) | How traffic leaves a workload that has no network card. Covers capture in the guest, name lookups, requests on the guest connection, the addresses that afakt always refuses, the connection to the server, limits, and failures. |
| [Network ingress](network-ingress.md) | How people reach a port in a workload that nobody can connect to directly. Covers finding ports, published ports and their states, the path of a connection, port forwards, previews in the browser, the editor, sharing, limits, audit, and failures. |
| [Network policies](network-policies.md) | The rules that allow or refuse a connection of a workload. Covers the rule table, its Cedar form, what a rule about a process may do, where each decision happens, how new rules get to a running workload, and what goes into the audit log. |
| [Network credentials](network-credentials.md) | How a workload uses models, forges, and other services without holding a secret. Covers where each secret is, its type, who adds it to a request and for which profile, the LLM gateway as a workload sees it, and Git. |
| [Process identity](process-identity.md) | How afakt finds out which program in a workload opened a connection. Covers the capture in the guest's kernel, the process information that the guest reports, what it's good for, and the gaps. |
| [Virtual machines on macOS](macos-vmm.md) | How afakt runs a workload's virtual machine on a Mac with Apple's Virtualization framework, how it confines its own processes, and what the Mac needs. |
| [Virtual machines on Linux](linux-vmm.md) | How afakt runs a workload's virtual machine on Linux with `cloud-hypervisor` and without root, how it confines the processes, and what the host needs. |
| [Virtual machines on Windows](windows-vmm.md) | How afakt runs a workload's virtual machine on Windows with the Host Compute Service, which rights that takes now and later, and what the computer needs. |
| [The path of a command](command-path.md) | How afakt workload exec reaches a process in a local workload, through the control socket, vsock, and containerd. Also covers its limits and the ways it fails. |

[The path of a command](command-path.md) describes the code on `main` and ends with the differences from the design. When you change that code, update the page in the same pull request.
