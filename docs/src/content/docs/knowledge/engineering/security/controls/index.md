---
type: Security Design
title: "afakt security controls"
sidebar:
  label: Overview
  order: 0
description: "The controls on local workloads, each linked to the threats it mitigates and the guarantees it satisfies."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-25"
---

# afakt security controls

`afakt workload --local` applies each of these controls on a Mac. Each one has a page that says how it works, where it stops, and which tests check it. Only the host side counts as a control.

- **Satisfies** links to the [host guarantees](../guarantees/).
- **Mitigates** links to the [threats](../threats/).
- **Tested** says how much of the control CI tests. Each page lists what must be true, with the tests for it. **In part** means that some of the list has no test. **Real guest** means that CI tests the whole list on a Mac with a running virtual machine, after a merge to `main`.

## Isolation

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C1](one-machine-per-workload.md) | One virtual machine for each workload | [G4](../guarantees/no-changes-to-other-workloads.md) | [R2](../threats/virtual-machine-process-takeover.md) | No |
| [C2](short-device-list.md) | Short device list | [G1](../guarantees/no-network.md) | [R2](../threats/virtual-machine-process-takeover.md) | No |
| [C3](separate-disks.md) | Separate disks for each guest | [G3](../guarantees/guest-disks-not-mounted.md), [G4](../guarantees/no-changes-to-other-workloads.md) | [R2](../threats/virtual-machine-process-takeover.md) | In part |

## Guest connection

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C4](one-kind-of-guest-request.md) | One kind of request from the guest | [G1](../guarantees/no-network.md) | [R1](../threats/host-process-takeover.md), [R8](../threats/data-sent-to-the-model-provider.md) | Yes |
| [C5](one-connection-per-boot.md) | One connection for each boot | None | [R1](../threats/host-process-takeover.md) | Yes |
| [C6](guest-message-limits.md) | Limits on guest messages | None | [R1](../threats/host-process-takeover.md) | In part |

## Host processes

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C7](control-key.md) | Control key for each workload | None | [R5](../threats/control-from-another-account.md) | Yes |
| [C8](minimal-supervisor-environment.md) | Minimal supervisor environment | [G2](../guarantees/no-credentials.md) | [R1](../threats/host-process-takeover.md) | In part |
| [C9](stop-without-the-guest.md) | Stop without the guest | [G5](../guarantees/stop-without-cooperation.md) | [R7](../threats/delayed-stop.md) | In part |

## Images

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C10](image-digests.md) | Digests on each image | None | [R4](../threats/unpublished-image.md) | In part |

## Limits

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C11](fixed-machine-size.md) | Fixed size for each virtual machine | None | [R6](../threats/mac-exhaustion.md) | In part |

## Model requests

These apply to workloads with an LLM profile.

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C12](credential-in-the-server.md) | Credential stays in the server | [G2](../guarantees/no-credentials.md) | [R9](../threats/model-credential-misuse.md) | Yes |
| [C13](private-model-socket.md) | Private socket for model requests | None | [R9](../threats/model-credential-misuse.md) | Yes |

## Copied repositories

These apply to `create --repo`.

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C14](no-programs-from-a-repository.md) | No programs from a repository | None | [R10](../threats/repository-code-on-the-mac.md) | Yes |
| [C15](only-the-checked-out-commit.md) | Only the checked-out commit | None | [R8](../threats/data-sent-to-the-model-provider.md) | In part |

## Inside the guest

These settings slow an attacker down. A guest's root can undo them, so no guarantee rests on them.

- Commands run as an ordinary user, with user ID 1000.
- The kernel refuses new modules after the boot, and each boot checks that it does.
- The scratch disk has to be empty at each boot. The host checks it too, before it copies the disk.
