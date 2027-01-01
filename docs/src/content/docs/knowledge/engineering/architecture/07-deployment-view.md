---
description: Where afakt's processes run in embedded and hosted mode, on each host OS, and how they receive releases.
generated:
  - role: generated
    harness: claude-code:2.1.346
    model: anthropic:claude-opus-5-6
    effort: high
    surface: sdk-cli
    session: sha-256-64:a0ecb0699f263ff2
    at: "2026-12-24T01:10:00Z"
status: draft
updated: "2026-12-31"
tags: [afakt, architecture]
title: Deployment view
type: Architecture Overview
sidebar: {order: 7}
---

# 7. Deployment view

In the new programs, `afakt-worker-next` [joins](../../rfcs/0023-spiffe-identities/joining.md) `afakt-server-next` over the worker API, also when both run on one computer. Its settings have no address of a server. `afakt worker start` starts `afakt-worker` from the same release directory as `afakt`.

## Embedded mode

In embedded mode, one `afakt-server` runs SQLite, Temporal, and NATS. Its API listens on loopback and a local socket.

Under `nats/` in the server's data folder, NATS keeps the stream for external events and the `AFAKT_CONTENT` bucket in files. Without a data folder, NATS uses a temporary one that it removes at shutdown. In the bucket are uploaded inputs and the output that workers sent, with a record of each one in the database.

If the machine is to run workloads, an `afakt-worker` runs beside the server, with a workload supervisor for each workload. The server never starts a worker. A person creates a [worker token](../../rfcs/0023-spiffe-identities/joining.md) on the server and gives it to the worker, which then [joins like any other](workloads/identity.md#identities). The server schedules workloads on that worker the same way it schedules workloads on another machine.

### Installation on a Mac (planned)

The [direct download](../../rfcs/0032-apple-clients/index.md#what-runs-on-this-mac) can connect to an existing server without running a local service. The operator can enable the worker and the embedded server independently. Even on the same Mac, the worker [enrolls with the server](../../rfcs/0023-spiffe-identities/joining.md).

Each service runs as a separate job in the user's login session. Ask for each service separately whether it should start at login and whether it should keep running after Quit. Logging out ends the session. A Mac App Store edition would connect to an existing server without local jobs.

## Hosted mode

![Clients connect to the servers through the ingress gateway. Workers send reports to the servers through a TCP passthrough connection balancer, and reservations and stops come back. Workload supervisors use it too. Values and rules come down to them, and records go back. Each supervisor passes sockets, keys, and values to its proxy. The guest connects to the proxy, which connects to sites on the Internet and to a server through the balancer. The servers share PostgreSQL, a Temporal cluster, and a NATS JetStream cluster.](./hosted.d2)

- **Servers.** One or more `afakt-server` processes behind the ingress gateway. Any server can serve any request. The design proposes active-active servers in one region and requires at least failover.
- **Shared services.** PostgreSQL, whose promotion must never lose an acknowledged epoch or fence. Default asynchronous replication can. The design requires safe promotion. Also a Temporal cluster and a NATS JetStream cluster that keeps three replicas of each stream. On creation, afakt requests three copies of `AFAKT_CONTENT`. An existing bucket keeps its number of copies.
- **Ingress gateway.** The front door for the web UI, the command-line tool, session attach, previews and sign-in, with no stickiness.
- **Connection balancer.** TCP passthrough for worker-server, supervisor-server, and proxy-server connections, so Transport Layer Security (TLS) ends at a server. A worker shows a certificate. Later, a supervisor and its proxy each show a [token for one service](../../rfcs/0023-spiffe-identities/tokens-and-routes.md#services-and-addresses). Each connection's hello raises a counter, and the server holding the older count closes its copy (proposed).
- **Addresses.** In the design, each service of the server, such as the worker API and the workload API, has [a listener and an address of its own](../../rfcs/0023-spiffe-identities/tokens-and-routes.md#services-and-addresses).
- **Telemetry.** Servers export OpenTelemetry data to the operator's own stack.
- **Identity.** afakt's own certificate authority and one trust domain per deployment. Each server needs its own intermediate before a second server runs.

## Worker hosts

Workers run directly on their hosts, not in containers, because they start lightweight virtual machines. Each workload supervisor is its own process, `afakt-workload`, with a child, `afakt-workload-proxy`. The child is the one that reads hostile data. It connects to sites, and it has a connection of its own to the server. In RFC-0019's [first version](../../rfcs/0019-workload-trust-boundary/steps.md#the-first-version), that connection and the supervisor's are the server's Unix socket, used as the same user, and the proxy has no sandbox. A later step confines it, on macOS with a custom sandbox profile. After a restart of the worker, the supervisor still runs. [Supervision](workloads/supervision.md#start) says how it stays on each system, and [how the next worker adopts it](workloads/supervision.md#adoption).

| | macOS | Linux | Windows |
| --- | --- | --- | --- |
| Architecture | arm64 | amd64 | amd64 |
| VM provider | vz, inside `afakt-workload` | `cloud-hypervisor`, started without root | Host Compute Service, through a privileged VM service |
| Disk hot-attach | USB mass storage | Proposed: virtio block, added over the API socket | Small Computer System Interface (SCSI) |
| Guest socket | vsock | Proposed: vsock, through a Unix socket | hvsock |
| Copy-on-write clone | `clonefile` | `FICLONE`, falling back to `copy_file_range` | ReFS block clone |
| Secret store | Keychain | Secret Service (proposed). A daemon encrypts in the database, with a key file. | Credential Manager |
| Service manager | launchd | systemd | Windows service manager |

A worker keeps verified Open Container Initiative (OCI) artifacts in its own cache and doesn't run a registry. It joins with a single-use, short-lived worker token, then keeps a lasting key and renews its certificate with the server.

On amd64, one guest kernel boots under `cloud-hypervisor` and Firecracker alike, through Advanced Configuration and Power Interface (ACPI) tables and Peripheral Component Interconnect (PCI) devices. CI boots it on both, so a later Firecracker driver can reuse it.

A developer who runs workloads on one computer starts an embedded server and a worker beside it. The command-line tool sends requests to the server, and the worker claims reservations there.

## Inference servers

As a direction, with its design open, inference servers run models on hosts with GPU compute. Only the server calls them, over gRPC, behind its model APIs.

## Environments

Besides local development, afakt runs in two shared environments, `dqt` and `prd`, each with a server and workers on macOS, Linux, and Windows hosts. Each environment gets its own trust domain and Temporal namespace. Which mode `dqt` and `prd` run is open, and so is whether local development uses embedded services or the host's own Temporal, PostgreSQL, and NATS.

## Releases and updates

- **Releases.** Every push to `main` produces a signed development release with a signed tag. It contains every afakt binary, the web UI, and the container images. Each artifact gets a keyless cosign signature, and macOS binaries get Developer ID signing and notarization. Guest images come as signed sets, and a worker verifies each set before it boots them.
- **Updates.** A server host pulls the newest release on a timer, or through `afakt self-update`, unless its pin file specifies a version. Rolling back means pinning the previous release. Workers follow the server's desired version, and the server downloads their release. The scheduler assigns new workloads to workers on the server's version. Who sets the desired version is open.
- **Planned Mac app.** Leave standalone installations to `afaktup`. Check for an existing service before registering another. If the server requests a different worker version, show the mismatch. Account for running jobs before replacing the whole signed bundle. Neither the worker nor `afaktup` can replace a file inside it. Only the store updates a store installation.
- **Handover.** On macOS and Linux, a process upgrades in place by handing its listening sockets to its successor. On Windows, the listeners close and reopen, and clients retry. See [the upgrade scenario](06-runtime-view.md#upgrade).
