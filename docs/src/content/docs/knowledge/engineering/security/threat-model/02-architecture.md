---
type: Threat Model
title: "Architecture"
sidebar:
  order: 2
description: The components of a local workload on the MAESTRO layers, the links between them and the paths that matter most.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-25"
---

# Phase 2: Architecture

This phase follows MAESTRO's architecture analysis (playbook 06, phase 2).

## Components

| Component | Runs as | What it does |
| --- | --- | --- |
| `afakt` | The user's account | Fetches the images and checks them. Starts a supervisor for each workload and sends it commands. Writes the guest's output to the user's terminal |
| `afakt-workload`, the supervisor | The user's account, without a sandbox | Owns one virtual machine from its start to its stop. Serves the control socket and the guest's one connection |
| Apple's virtual machine process | The user's account, in a macOS sandbox | Runs the guest and emulates its devices |
| Guest | Its own Linux kernel | Runs containerd and one Alpine container. The user's commands run in that container |
| State folder | Files of the user's account | Contains a private folder for each workload. By default, macOS keeps the image cache and logs in separate folders |
| GitHub's container registry | GitHub | Serves the guest's kernel, system disk, and container image |

The virtual machine has four disks, a socket device, and a source of random numbers. It has no network interface, shared folder, console, or display.

## Layer mapping

| Layer | Components |
| --- | --- |
| L1 Foundation models | None |
| L2 Data operations | The workspace disk and the scratch disk |
| L3 Agent frameworks | None |
| L4 Deployment infrastructure | `afakt`, the supervisor, Apple's virtual machine process, the guest, and the images |
| L5 Evaluation and observability | A supervisor log for each workload. It goes away with the workload, except for the logs of the last 5 failed starts |
| L6 Security and compliance | The control key, the key of each boot, and the image digests |
| L7 Agent ecosystem | The user |

## Links

| Link | Protocol and authentication |
| --- | --- |
| `afakt` to the supervisor | A Unix socket at `afakt/ID/control` under the user's private temporary directory. The key stays with the boot record. Each connection starts with the workload's key |
| Guest to the supervisor | One virtual socket connection for each boot, with Transport Layer Security (TLS) 1.3 and HTTP/2. The guest dials it. Each side accepts only the other one's certificate for this boot. The supervisor then closes the port |
| Guest to `afakt` | Streams inside that connection. The supervisor checks each frame before `afakt` gets it |
| `afakt` to the registry | HTTPS, without a sign-in. `afakt` doesn't read registry credentials |

## Critical paths

1. **Launch.** Registry → `afakt`, which checks digests → the workload's folder → supervisor → guest. The guest's kernel comes in this way.
2. **Guest output.** Guest → supervisor, which reads and checks the frames → `afakt`, which reads them again → the user's terminal.
3. **Guest requests.** Guest → supervisor. The supervisor refuses each connection that the guest requests. The guest gets its container image as a read-only disk.
4. **Stop.** `afakt` → supervisor → Apple's virtual machine process.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
