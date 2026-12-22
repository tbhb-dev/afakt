---
type: Threat Model
title: "Trust boundaries"
sidebar:
  order: 4
description: The trust zones of a local workload, the crossings between them, and the guarantees the host makes whatever the guest does.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 4: Trust boundaries

This phase follows MAESTRO's trust boundary analysis (playbook 06, phase 4).

![Trust zones and the crossings between them. The guest has a crossing to Apple's virtual machine process, one to the supervisor, and one to the afakt command. The afakt command has one to the supervisor and one to the image registry.](./trust-zones.d2)

## Trust zones

| Zone | Trust |
| --- | --- |
| Z1 Guest: the kernel, containerd, the container, and guest root | Untrusted. It's one zone, without a boundary inside it |
| Z2 Apple's virtual machine process, one for each workload | Lost once a guest escapes the hypervisor. macOS sandboxes it |
| Z3 The user's account: `afakt`, each supervisor, the state folder, and the terminal | Trusted. It's one zone, because these processes and the user's other programs all have the same rights |
| Z4 GitHub's container registry | External. The guest runs the content that it serves |

## Crossings

| ID | Crossing | What crosses | What protects it |
| --- | --- | --- | --- |
| TB1 | Guest to Apple's virtual machine process | Requests to the disks and the socket device, and to a source of random numbers | The hypervisor and the process's sandbox (C1), and a short device list (C2) |
| TB2 | Guest to supervisor | The stream protocol, answers during the boot, and requests for image parts | One connection (C5), size and count limits (C6), and one kind of request (C4) |
| TB3 | Guest to `afakt` and the terminal | The output, the errors, and the exit status of each command | A frame size limit (C6). `afakt` doesn't filter the text |
| TB4 | Local process to supervisor | Commands for the guest, and stops | The control key and private folders (C7) |
| TB5 | `afakt` to the registry | The image that `latest` names, and its parts | HTTPS and digests (C10). `afakt` doesn't check who published the image |

The guest crosses TB2 and TB3 into processes that have all the user's rights. Neither process has a sandbox.

## Host guarantees

These are true whatever the guest does, unless it takes over a process on the Mac.

| ID | Guarantee | Upheld by |
| --- | --- | --- |
| G1 | The guest has no access to a network, and the host doesn't open connections for it | C2, C4 |
| G2 | afakt gives the guest no credential | C8 |
| G3 | The host never mounts or reads the file system on a disk that a guest wrote | C3 |
| G4 | A guest can't change a file that another workload uses | C1, C3 |
| G5 | The host can stop a guest that doesn't cooperate | C9 |

## Implicit trust assumptions

| ID | Assumption | Relied on by |
| --- | --- | --- |
| IT1 | Apple's virtual machine process stays in its sandbox. A manual check on macOS 27.2 called `sandbox_check` on two running processes and found both sandboxed. No test repeats it, and afakt doesn't check at launch | TB1 |
| IT2 | The user's `PATH` leads to the real `oras`, `jq`, and `shasum` | TB5 |
| IT3 | A control sequence from a guest can't run code through the user's terminal | TB3 |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
