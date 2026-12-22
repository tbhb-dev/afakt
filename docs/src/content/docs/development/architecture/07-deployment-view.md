---
description: Where afakt's processes run in embedded and hosted mode, on each host OS, and how they receive releases.
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-22T05:04:25Z"
status: draft
updated: "2026-12-22"
tags: [afakt, architecture]
title: Deployment view
type: Architecture Overview
---

# 7. Deployment view

## Embedded mode

One machine runs one `afakt server`. It runs a worker in process and embeds SQLite, Temporal, and NATS. The API listens on loopback and on a local socket. A workload supervisor runs beside it for each workload. Embedded mode is always one server.

## Hosted mode

![Clients connect to the servers through the ingress gateway. Workers and workload supervisors connect to the servers through a TCP passthrough link balancer. The servers share PostgreSQL, a Temporal cluster, and a NATS JetStream cluster.](./hosted.d2)

- **Servers.** One or more `afakt server`s behind the ingress gateway. Any server can serve any request. The design proposes active-active servers in one region and requires at least failover.
- **Shared services.** PostgreSQL, whose promotion must never lose an acknowledged epoch or fence. Default asynchronous replication can. The design requires safe promotion. Also a Temporal cluster and a NATS JetStream cluster that keeps three replicas of each stream.
- **Ingress gateway.** The front door for the web UI, the command-line tool, session attach, previews and sign-in, with no stickiness.
- **Link balancer.** TCP passthrough for worker links and supervisor links, so mutual Transport Layer Security (TLS) ends at a server. Each link's hello raises a counter, and the server holding the older count closes its copy (proposed).
- **Telemetry.** Servers export OpenTelemetry data to the operator's own stack.
- **Identity.** afakt's own certificate authority and one trust domain per deployment. Each server needs its own intermediate before a second server runs.

## Worker hosts

Workers run directly on their hosts, not in containers, because they start lightweight virtual machines. Each workload supervisor is its own process. A worker restart leaves it running. How to install supervisors as services and hand them over in a worker upgrade is open.

| | macOS | Linux | Windows |
| --- | --- | --- | --- |
| Architecture | arm64 | amd64 | amd64 |
| VM provider | vz, inside `afakt-workload` | Open. The recommendation is Firecracker. | Host Compute Service |
| Disk hot-attach | USB mass storage | Depends on the VM provider | Small Computer System Interface (SCSI) |
| Guest socket | vsock | Depends on the VM provider | hvsock |
| Copy-on-write clone | `clonefile` | `FICLONE`, falling back to `copy_file_range` | ReFS block clone |
| Secret store | Keychain | Secret Service. A file store for daemons is open. | Credential Manager |
| Service manager | launchd | systemd | Windows service manager |

A worker keeps verified Open Container Initiative (OCI) artifacts in its own cache and doesn't run a registry. It enrolls with a single-use join token, then keeps an enrollment key and renews its certificate over the worker link.

The amd64 guest kernel, `virtio-amd64`, boots under `Cloud Hypervisor` v55.0 and Firecracker v1.19.0. It uses Advanced Configuration and Power Interface (ACPI) for hardware discovery and Peripheral Component Interconnect (PCI) for VirtIO devices. `Cloud Hypervisor` adds a disk to a running guest through ACPI PCI hot-plug. Firecracker needs `--enable-pci` and a nonzero `pcie_hotplug_ports`, and adds a disk through native PCI Express hot-plug, a [developer preview in that release](https://github.com/firecracker-microvm/firecracker/blob/v1.19.0/docs/device-hotplug.md). Both hot-plug drivers are built in. On December 22, 2026, this Linux 7.3.9 kernel, built with LLVM 23.1.8, measured 29,646,808 bytes. That's 9.53% more than the 27,066,328-byte legacy boot mode image measured on December 21, 2026. See [issue #445](https://github.com/tbhb-dev/afakt/issues/445) and the [Firecracker v1.19.0 kernel policy](https://github.com/firecracker-microvm/firecracker/blob/v1.19.0/docs/kernel-policy.md#booting-with-acpi-x86_64-only).

## Environments

Besides local development, afakt runs in two shared environments, `dqt` and `prd`, each with a server and workers on macOS, Linux, and Windows hosts. Each environment gets its own trust domain and Temporal namespace. Which mode `dqt` and `prd` run is open, and so is whether local development uses embedded services or the host's own Temporal, PostgreSQL, and NATS.

## Releases and updates

- **Releases.** Every push to `main` produces a signed development release with a signed tag. It contains every afakt binary, the web UI, and the container images. Each artifact gets a keyless cosign signature, and macOS binaries get Developer ID signing and notarization. Guest images come as signed sets, and a worker verifies each set before it boots them.
- **Updates.** A server host pulls the newest release on a timer, or through `afakt self-update`, unless its pin file specifies a version. Rolling back means pinning the previous release. Workers follow the server's desired version, and the server downloads their release. It accepts workers at its own version and the one before. Who sets the desired version is open.
- **Handover.** On macOS and Linux, a process upgrades in place by handing its listening sockets to its successor. On Windows, the listeners close and reopen, and clients retry. See [the upgrade scenario](06-runtime-view.md#upgrade).
