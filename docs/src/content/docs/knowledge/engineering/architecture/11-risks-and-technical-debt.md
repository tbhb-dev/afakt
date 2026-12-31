---
description: Design risks in afakt's architecture and the open work that answers each.
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-25T02:31:22Z"
status: draft
updated: "2026-12-30"
tags: [afakt, architecture]
title: Risks and technical debt
type: Architecture Overview
sidebar: {order: 11}
---

# 11. Risks and technical debt

These are risks in the design itself. A gap between the code and the design appears as a draft marker on the page that describes it, and this page doesn't list it as debt.

## Risks

| Risk | Why it matters | Handling |
| --- | --- | --- |
| The flood guard of the guest connection hasn't passed its gate. | A hostile guest could starve the requests to its own workload. | For the programs in use, the fixed variant passes all but three cases offline, and the gate is open until it passes in VMs. The guest's HTTP API needs a [counter in the host's client](workloads/vm-control-api.md#the-frame-counter) instead, which isn't built. |
| Denying a flow at admission alone leaves open flows running. | A revoked destination is still reachable until the connection ends. | The design closes open connections that a new policy revision denies. A spike showed that denial at admission alone fails, and testing the reset is still open. |
| A stale cleanup can act on a later launch in the same workload. | One launch's cleanup could stop another's processes. | A prototype failed 11 of 12 cases. The design proposes a guarded change on the launch ID and the instance number. |
| On vz, the VM runs inside `afakt-workload`. | A supervisor crash ends the launch as `lost`. | By design on vz. Re-keying a surviving guest is open and applies only where the hypervisor runs outside the supervisor. |
| The embedded Temporal server takes time to restart. | An upgrade or crash can stall workflows. | One measurement showed a 26 s gap, so it counts as an outage until a new handover measurement. |
| Telemetry loss blinds detectors. | A dropped collector batch hides faults from the detectors that read telemetry. | Proposed: measure telemetry loss. The outside probe is the one detection channel that works independently of the server. |
| Store growth has no bound until the design decides retention. | Records, transcripts, and telemetry grow until a disk fills. | The design sets retention for idempotency keys, model request records, outbox rows, images, and [the disks of workloads](workloads/storage.md#deletion-by-age). For the [audit log](audit/storage.md#growth), there's a proposal with a forecast. It keeps tasks and conversations, with their launches and transcripts, until somebody deletes them, and alarm occurrences without a limit. A retention time and a forecast of the volume still need a design. |
| Model and Model Context Protocol (MCP) clients differ in their timeouts. | A long tool call can fail inside the harness before the gateway answers. | The gateway sends progress and answers before each harness's measured deadline. |

## Technical debt

None recorded yet. Debt enters this table when the design accepts a shortcut on purpose and names how to pay it back.
