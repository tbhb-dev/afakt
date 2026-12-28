---
type: Threat Model
title: "Host guarantees"
sidebar:
  label: Overview
  order: 0
description: "What the host promises about a local workload, whatever its guest does."
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-26"
---

# Host guarantees

These are true whatever the guest does, unless it takes over a process on the computer.

| ID | Guarantee | Upheld by |
| --- | --- | --- |
| [G1](no-private-networks.md) | The host opens connections for a guest only to public addresses and to private ones that the user allowed, and no other computer can connect to the guest | [C2](../controls/short-device-list.md), [C4](../controls/one-kind-of-guest-request.md), [C14](../controls/public-addresses-only.md) |
| [G2](no-credentials.md) | afakt gives the guest no credential but the key for its own connection | [C8](../controls/minimal-supervisor-environment.md), [C12](../controls/credential-in-the-server.md) |
| [G3](guest-disks-not-mounted.md) | The host never mounts or reads the file system on a disk that a guest wrote | [C3](../controls/separate-disks.md) |
| [G4](no-changes-to-other-workloads.md) | A guest can't change a file that another workload uses | [C1](../controls/one-machine-per-workload.md), [C3](../controls/separate-disks.md) |
| [G5](stop-without-cooperation.md) | The host can stop a guest that doesn't cooperate | [C9](../controls/stop-without-the-guest.md) |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
