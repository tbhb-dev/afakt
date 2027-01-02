---
type: Security Design
title: "afakt security controls"
sidebar:
  label: Overview
  order: 0
description: "The controls on local workloads and the webhook route, each linked to the threats it mitigates and the guarantees it satisfies."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-30"
---

# afakt security controls

`afakt workload --local` applies these controls on a Mac and on Linux. Where the two differ, the page says so. [C19](webhook-signature.md) is different, because the server applies it to GitHub's webhooks. [C15](private-image-signature.md) and [C16](packages-token-stays-with-github.md) apply to afakt's private image: `create` and `run` ask the server to check and download it each time, and a named worker doesn't. Both need a saved packages token, and the controls for model requests need a saved model credential. The server can save either one only on a Mac. Each one has a page that says how it works, where it stops, and which tests check it. Only the host side counts as a control.

- **Satisfies** links to the [host guarantees](../guarantees/).
- **Mitigates** links to the [threats](../threats/).
- **Tested** says how much of the control CI tests. Each page lists what must be true, with the tests for it. **In part** means that some of the list has no test. **Real guest** means that CI tests the whole list on a Mac with a running virtual machine, after a merge to `main`. CI boots a guest on Linux too, but these pages don't count that.

## Isolation

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C1](one-machine-per-workload.md) | One virtual machine for each workload | [G4](../guarantees/no-changes-to-other-workloads.md) | [R2](../threats/virtual-machine-process-takeover.md) | In part |
| [C2](short-device-list.md) | Short device list | [G1](../guarantees/no-private-networks.md) | [R2](../threats/virtual-machine-process-takeover.md) | Yes |
| [C3](separate-disks.md) | Separate disks for each guest | [G3](../guarantees/guest-disks-not-mounted.md), [G4](../guarantees/no-changes-to-other-workloads.md) | [R2](../threats/virtual-machine-process-takeover.md) | In part |

## Guest-supervisor connection

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C4](one-kind-of-guest-request.md) | One kind of request from the guest | [G1](../guarantees/no-private-networks.md) | [R1](../threats/host-process-takeover.md) | Yes |
| [C5](one-connection-per-boot.md) | One connection for each boot | None | [R1](../threats/host-process-takeover.md) | In part |
| [C6](guest-message-limits.md) | Limits on guest messages | None | [R1](../threats/host-process-takeover.md) | In part |

## Host processes

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C7](control-key.md) | Control key for each workload | None | [R2](../threats/virtual-machine-process-takeover.md) | Yes |
| [C8](minimal-supervisor-environment.md) | Minimal supervisor environment | [G2](../guarantees/no-credentials.md) | [R1](../threats/host-process-takeover.md) | In part |
| [C9](stop-without-the-guest.md) | Stop without the guest | [G5](../guarantees/stop-without-cooperation.md) | [R7](../threats/delayed-stop.md) | In part |

## Images

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C10](image-digests.md) | Digests on each image | None | [R4](../threats/unpublished-image.md) | In part |
| [C15](private-image-signature.md) | Signature on the private image | None | [R4](../threats/unpublished-image.md) | Yes |
| [C16](packages-token-stays-with-github.md) | Packages token goes only to GitHub | None | [R11](../threats/packages-token-misuse.md) | Yes |

## Limits

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C11](fixed-machine-size.md) | Fixed size for each virtual machine | None | [R6](../threats/host-exhaustion.md) | In part |

## Model requests

These apply to workloads with an LLM profile.

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C12](credential-in-the-server.md) | Credential stays in the server | [G2](../guarantees/no-credentials.md) | [R9](../threats/model-credential-misuse.md) | Yes |

## Network

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C14](public-addresses-only.md) | Public addresses only | [G1](../guarantees/no-private-networks.md) | [R10](../threats/attacks-on-other-computers.md) | Yes |

## Copied repositories

These apply to `create --repo`.

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C17](no-programs-from-a-repository.md) | No programs from a repository | None | [R12](../threats/repository-code-on-the-host.md) | Yes |
| [C18](only-the-checked-out-commit.md) | Only the chosen commit | None | [R8](../threats/data-sent-out-by-a-guest.md) | In part |

## Webhooks

This applies to the server's route for GitHub's webhooks.

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C19](webhook-signature.md) | Signature on each webhook | None | [R14](../threats/forged-webhook.md), [R16](../threats/webhook-flood.md), [R17](../threats/strangers-text-in-a-webhook.md), [R19](../threats/receiver-takeover.md) | Yes |

## Telemetry

This applies only if the user sets an address for a collector.

| ID | Control | Satisfies | Mitigates | Tested |
| --- | --- | --- | --- | --- |
| [C13](telemetry-off-by-default.md) | Telemetry off by default | None | [R5](../threats/telemetry-read-by-others.md) | In part |

## Inside the guest

These settings slow an attacker down. A guest's root can undo them, so no guarantee rests on them.

- Commands run as an ordinary user, with user ID 1000.
- The kernel refuses new modules after the boot, and each boot checks that it does.
- The scratch disk has to be empty at each boot. The host checks it too, before it copies the disk.
