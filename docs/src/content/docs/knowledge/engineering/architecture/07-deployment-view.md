---
description: Where afakt's processes run in embedded and hosted mode, on each host OS, and how they receive releases.
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-22T05:04:25Z"
status: draft
updated: "2026-12-23"
tags: [afakt, architecture]
title: Deployment view
type: Architecture Overview
sidebar: {order: 7}
---

# 7. Deployment view

## Embedded mode

One machine runs one `afakt server`. It runs a worker in process, which enrolls like any remote worker, and embeds SQLite, Temporal, and NATS. The API listens on loopback and on a local socket. A workload supervisor runs beside it for each workload. Embedded mode is always one server.

## Hosted mode

![Clients connect to the servers through the ingress gateway. Workers and workload supervisors connect to the servers through a TCP passthrough link balancer. The servers share PostgreSQL, a Temporal cluster, and a NATS JetStream cluster.](./hosted.d2)

- **Servers.** One or more `afakt server`s behind the ingress gateway. Any server can serve any request. The design proposes active-active servers in one region and requires at least failover.
- **Shared services.** PostgreSQL, whose promotion must never lose an acknowledged epoch or fence. Default asynchronous replication can. The design requires safe promotion. Also a Temporal cluster and a NATS JetStream cluster that keeps three replicas of each stream.
- **Ingress gateway.** The front door for the web UI, the command-line tool, session attach, previews and sign-in, with no stickiness.
- **Link balancer.** TCP passthrough for worker links and supervisor links, so mutual Transport Layer Security (TLS) ends at a server. Each link's hello raises a counter, and the server holding the older count closes its copy (proposed).
- **Telemetry.** Servers export OpenTelemetry data to the operator's own stack.
- **Identity.** afakt's own certificate authority and one trust domain per deployment. Each server needs its own intermediate before a second server runs.

## Worker hosts

Workers run directly on their hosts, not in containers, because they start lightweight virtual machines. Each workload supervisor is its own process, `afakt-workload`, with a confined child, `afakt-workload-proxy`, that reads what the guest sends. On macOS a custom sandbox profile confines the child. A worker restart leaves the supervisor running. How to install supervisors as services and hand them over in a worker upgrade is open.

| | macOS | Linux | Windows |
| --- | --- | --- | --- |
| Architecture | arm64 | amd64 | amd64 |
| VM provider | vz, inside `afakt-workload` | `cloud-hypervisor`, started without root | Host Compute Service, through a privileged VM service |
| Disk hot-attach | USB mass storage | Proposed: VirtIO block, added over the API socket | Small Computer System Interface (SCSI) |
| Guest socket | vsock | Proposed: vsock, through a Unix socket | hvsock |
| Copy-on-write clone | `clonefile` | `FICLONE`, falling back to `copy_file_range` | ReFS block clone |
| Secret store | Keychain | Secret Service. A file store for daemons is open. | Credential Manager |
| Service manager | launchd | systemd | Windows service manager |

A worker keeps verified Open Container Initiative (OCI) artifacts in its own cache and doesn't run a registry. It enrolls with a single-use join token, then keeps an enrollment key and renews its certificate over the worker link.

On amd64, one guest kernel boots under `cloud-hypervisor` and Firecracker alike, through Advanced Configuration and Power Interface (ACPI) tables and Peripheral Component Interconnect (PCI) devices. CI boots it on both, so a later Firecracker driver can reuse it.

As a direction, `afakt workload` commands with `--local` start `afakt-workload` on this machine directly. The server, a worker, Temporal, and the database take no part.

## Inference servers

As a direction, with its design open, inference servers run models on hosts with GPU compute. Only the server calls them, over gRPC, behind its model APIs.

## Environments

Besides local development, afakt runs in two shared environments, `dqt` and `prd`, each with a server and workers on macOS, Linux, and Windows hosts. Each environment gets its own trust domain and Temporal namespace. Which mode `dqt` and `prd` run is open, and so is whether local development uses embedded services or the host's own Temporal, PostgreSQL, and NATS.

## Releases and updates

- **Releases.** Every push to `main` produces a signed development release with a signed tag. It contains every afakt binary, the web UI, and the container images. Each artifact gets a keyless cosign signature, and macOS binaries get Developer ID signing and notarization. Guest images come as signed sets, and a worker verifies each set before it boots them.
- **Updates.** A server host pulls the newest release on a timer, or through `afakt self-update`, unless its pin file specifies a version. Rolling back means pinning the previous release. Workers follow the server's desired version, and the server downloads their release. It accepts workers at its own version and the one before. Who sets the desired version is open.
- **Handover.** On macOS and Linux, a process upgrades in place by handing its listening sockets to its successor. On Windows, the listeners close and reopen, and clients retry. See [the upgrade scenario](06-runtime-view.md#upgrade).
