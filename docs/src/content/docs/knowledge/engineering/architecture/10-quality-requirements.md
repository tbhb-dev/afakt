---
description: Quality scenarios for afakt and how each one is checked.
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-20T16:47:31Z"
status: draft
updated: "2026-12-30"
tags: [afakt, architecture]
title: Quality requirements
type: Architecture Overview
sidebar: {order: 10}
---

# 10. Quality requirements

The first five qualities are the quality goals in [section 1](01-introduction-and-goals.md). This page lists the targets the design states and the figures a spike measured. It doesn't add targets of its own. A measured figure describes one spike's setup and guarantees nothing more. Where the design has no target yet, the scenario says so.

## Quality tree

| Quality | Refined by |
| --- | --- |
| Isolate | Network containment, credential custody, hostile guest input |
| Own once | Fencing, idempotency |
| Record | Records before effects, the event relay |
| End | Launch end, cancellation |
| Keep serving and tell | Restarts, upgrades, failover, alarms |
| Start fast | Start latency, suspend, and resume |
| Serve people | Web UI budgets, accessibility |

## Scenarios

### Isolate

| Stimulus | Response | Measure |
| --- | --- | --- |
| A guest tries another way onto the network. | Its one path out is the guest-supervisor connection. The supervisor refuses private, loopback, link-local, metadata, and rebound addresses for TCP and User Datagram Protocol (UDP). | A device inventory counts zero Network Interface Cards (NIC). Tests run a hostile guest with capture removed. |
| An answer comes back from a provider. | The harness gets the same bytes, compressed or not, and each piece before the provider sends the next one. An answer that breaks off never looks complete. | Tested with random bytes, headers, and splits into reads, and with `gzip`, `br`, and `zstd` from the harness to the provider. |
| A scan after a run looks for credentials. | Raw and encoded keys are absent from logs, records, harness homes, process arguments, and environments. | A spike's scan of 149,051 files found none. |
| A hostile guest floods the guest-supervisor connection. | The guard trips while the supervisor keeps running, and honest bulk traffic doesn't trip it. | A corrected guard, run once offline, tripped within 51 to 197 ms and passed all but three cases. The hostile-guest test still has to pass in VMs. |
| A tool call sends hostile input. | The gateway refuses batches, deep nesting, oversize bodies, and mismatched headers, and sends nothing to the upstream. | Gateway tests. |
| The gateway forwards a model request. | The upstream sees the same headers in the same order and case. The credentials are the one change. | A recorder upstream. |
| A revoked worker tries to act. | Revoking closes its session and refuses renewal. A verifier that's offline still accepts it until its certificate expires, about 1 hour later. | A spike closed an online session in 0.4 ms and refused the next handshake. The durable revocation records aren't built. |

### Own once

| Stimulus | Response | Measure |
| --- | --- | --- |
| A superseded supervisor writes. | The instance number check refuses the write. | Database tests. |
| A stale session owner appends. | The append fails on the owner epoch and the expected last sequence. | Transcript tests. |
| A workload with an instance gets a request for another. | The database allows at most one instance of a workload that hasn't ended, and one workload for each disk. | A unique index and a test. |
| A client retries a request with its idempotency key. | It gets the first response. The same key with a different body gets 422. | API tests. |
| A client writes with a stale `metadata.generation`. | `412 revision-mismatch`, and the command-line tool exits 75. | API and command-line tool tests. |
| 50 requests meet an expired model token at once. | One refresh, and all 50 succeed. | Gateway tests. |

### Record

| Stimulus | Response | Measure |
| --- | --- | --- |
| The gateway can't write a model request record or a tool call intent. | The gateway doesn't send the request upstream. | Gateway tests. A spike measured the intent record 3.8 to 12.2 ms ahead of a remote upstream's call. |
| A transaction commits late. | The relay publishes it on its next pass and never skips it. | Relay tests. Proposed: a row pending over 5 minutes raises `event-relay-stalled`. |
| The object store is down when somebody creates a task or a conversation. | A retryable 503, and the server commits nothing. | API tests. |

### End

| Stimulus | Response | Measure |
| --- | --- | --- |
| A launch ends. | Its model streams close within 1 s of the commit, and later requests get 403. | Target: within 1 s. One test for each blocked state and for a dial. A spike measured about 1.0 s, once each on vz, Firecracker, and Host Compute Service (HCS). |
| A launch ends during a tool call. | The call is cut, and the upstream receives the cancel. | A spike with an in-process probe, one run per cell, measured under 1 ms for the cut, and the cancel within 0.9 ms on vz and 0.2 ms on Firecracker and HCS. |
| An operator cancels a launch. | Cancelling always works. The command-line tool exits 0 for `succeeded` and 1 for any other outcome, `cancelled` included. | Acceptance checks. |

Spikes measured Linux on Firecracker, before `cloud-hypervisor` became the Linux VM provider. The Linux figures here are Firecracker's until `cloud-hypervisor` gets its own.

### Keep serving and tell

| Stimulus | Response | Measure |
| --- | --- | --- |
| The server restarts during a run. | A headless run finishes. The worker keeps the guest and continues the output with no duplicates. Over the Agent Client Protocol (ACP), the restart [interrupts the running turn](agents/execution.md#a-lost-session-owner), and the next message continues the conversation (proposed). | Acceptance checks. |
| The server upgrades. | On macOS and Linux, clients see a pause, not refused connections. On Windows, the listeners close and reopen, and clients retry. A failed handover leaves the old process serving. | Target: under 2 s for the embedded services. A Temporal restart gap measured once at 26 s counts as an outage. |
| A server in hosted mode dies. | Another server takes its owner leases. | Recommended: a lease Time To Live (TTL) of 15 s with renewal every 5 s and a 3 s margin. |
| A worker stops reporting during a launch. | Proposed: the launch shows as unreachable and goes on. The server never starts a second copy. Only a person ends it, or removes the worker. | Proposed: unreachable after 1 minute. `launch-stuck` at 20 minutes. |
| The server goes down. | A probe outside the server raises the alarm. | Proposed: the probe fails for 5 minutes, and the operator acknowledges within 5 minutes. |
| A detector raises an alarm. | The first responder in its chain takes a turn within the window of the alarm's level. | Proposed windows. Target: every active alarm has a detector. |

### Start fast

| Stimulus | Response | Measure |
| --- | --- | --- |
| A launch starts on a warm guest. | The harness produces its first output. | Target: first output under 10 s, warm, on vz. |
| A workload runs a command. | It starts in a guest. | Spike medians over 15 runs: cold 1.65 s on vz, 10.91 s on Firecracker, 2.00 s on HCS. Warm 162, 290, and 101 ms. No tail yet. |
| A conversation goes on in a new instance. | The disks attach and the harness loads its session. | Spike figures: hot-attach 1.33 s on vz, 62 ms on Firecracker, 53 ms on HCS. From agent start to the session loading, 2.4, 4.3 and 1.0 s, Before that, Firecracker spent 17.6 to 20.4 s booting to the guest agent, which a warm pool hides. |

Spikes measured Linux on Firecracker, before `cloud-hypervisor` became the Linux VM provider. The Linux figures here are Firecracker's until `cloud-hypervisor` gets its own.

### Serve people

| Stimulus | Response | Measure |
| --- | --- | --- |
| A browser loads the dashboard. | The first route is small. | At most 200 KiB of gzipped JavaScript and 50 KiB of gzipped CSS, enforced by a Bazel test. |
| Someone uses the dashboard with assistive technology. | Every view works. | WCAG 2.2, level AA. |
