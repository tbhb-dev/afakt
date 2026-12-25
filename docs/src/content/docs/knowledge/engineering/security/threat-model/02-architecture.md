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
| `afakt-server` | The user's account, without a sandbox | With an LLM profile, puts the credential into the workload's model requests and sends them to the model provider |
| Apple's virtual machine process | The user's account, in a macOS sandbox | Runs the guest and emulates its devices |
| Guest | Its own Linux kernel | Runs containerd and one Alpine container. The user's commands run in that container |
| State folder | Files of the user's account | Contains a private folder for each workload. By default, macOS keeps the image cache and logs in separate folders |
| GitHub's container registry | GitHub | Serves the guest's kernel, system disk, and container image |
| Model provider | Anthropic | Answers model requests |
| Telemetry collector | Whoever the user chose | Only if the user sets an address for it: receives records of the calls to the registry |

The virtual machine has four disks, a socket device, and a source of random numbers. It has no network interface, shared folder, console, or display.

## Layer mapping

| Layer | Components |
| --- | --- |
| L1 Foundation models | The model provider, with an LLM profile |
| L2 Data operations | The workspace disk and the scratch disk |
| L3 Agent frameworks | None from afakt. The user can start an agent in the guest |
| L4 Deployment infrastructure | `afakt`, the supervisor, `afakt-server`, Apple's virtual machine process, the guest, and the images |
| L5 Evaluation and observability | A supervisor log for each workload. It goes away with the workload, except for the logs of the last 5 failed starts. With an LLM profile, also a log of the workload's connections, which stays, and a line in the server's log for each model request. `afakt` can also send records of its calls to the registry to a collector |
| L6 Security and compliance | The control key, the key of each boot, the image digests, and the model credential in the user's keychain |
| L7 Agent ecosystem | The user |

## Links

| Link | Protocol and authentication |
| --- | --- |
| `afakt` to the supervisor | A Unix socket at `afakt/ID/control` under the user's private temporary directory. The key stays with the boot record. Each connection starts with the workload's key |
| Guest to the supervisor | One virtual socket connection for each boot, with Transport Layer Security (TLS) 1.3 and HTTP/2. The guest dials it. Each side accepts only the other one's certificate for this boot. The supervisor then closes the port |
| Guest to `afakt` | Streams inside that connection. The supervisor checks each frame before `afakt` gets it |
| Supervisor to `afakt-server` | The Unix socket `link.sock` in a private folder, with HTTP/2. Both sides check that the other one runs as the same user |
| `afakt-server` to the model provider | HTTPS to `api.anthropic.com`, with the user's credential |
| `afakt` to the registry | HTTPS, without a sign-in. `afakt` doesn't read registry credentials |
| `afakt` to the telemetry collector | gRPC to the user's address, encrypted only with `https`. It doesn't exist without that address |

## Critical paths

1. **Launch.** Registry → `afakt`, which checks digests → the workload's folder → supervisor → guest. The guest's kernel comes in this way.
2. **Guest output.** Guest → supervisor, which reads and checks the frames → `afakt`, which reads them again → the user's terminal.
3. **Guest requests.** Guest → supervisor. Without an LLM profile, the supervisor refuses each connection that the guest requests. The container image comes as a read-only disk.
4. **Model requests.** With an LLM profile: guest → supervisor → `afakt-server`, which adds the credential → model provider. The answers come back the same way.
5. **Stop.** `afakt` → supervisor → Apple's virtual machine process.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
