---
type: Threat Model
title: "Threat actors"
sidebar:
  order: 3
description: Who attacks afakt, what each starts with, what it wants and how it gets in, ranked by priority.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 3: Threat actors

This phase follows MAESTRO's threat actor analysis (playbook 06, phase 3). Each actor has a short persona: one sentence that says what that attacker is after in afakt.

## Catalog

| ID | Actor | Category | Capability | Motivation | Priority |
| --- | --- | --- | --- | --- | --- |
| TA1 | Injected agent | Compromised agent | High | Whatever the author of the injected text is after | Critical |
| TA2 | Poisoned repository or toolchain | External attacker, supply chain | High | Credentials, persistence, reach into later runs | Critical |
| TA3 | Runaway agent | Compromised agent, no attacker | Moderate | None: a goal pursued too far | High |
| TA4 | Network neighbor | Compromised device or service on the operator's network | Moderate | Spend, code execution, secrets | High |
| TA5 | Co-tenant on a host | Another process on a worker or server host | Moderate | Its own ends, done with afakt's authority | Low: out of scope |
| TA6 | Internet attacker | External attacker | Moderate to high | Financial, opportunistic | Medium |
| TA7 | Forge account takeover | External attacker | High | Code into the operator's output | High |
| TA8 | Provider-side failure | Upstream | n/a | n/a | Low |
| TA9 | Automated scanners and attack agents | Automated | Low to high | Opportunistic | Low |
| TA10 | Nation-state | Nation-state | Advanced | Reach through the supply chain | Low |

## Profiles

### TA1: Injected agent

*Persona.* A harness that read a sentence in a README, an issue, a pull request comment, a web page, or tool output, and now works for whoever wrote it.

- **Starts with:** what its agent has. That means a shell, root in the VM when its profile allows root or Docker, and the egress its profile allows. It also has the workspace, `/output`, the model on the operator's account, and the tools that its Model Context Protocol (MCP) grants allow.
- **Targets:**
  - private repository source, sent out over egress
  - the patch and `commit-msg.md`, to get code into the forge through the committer
  - `pr-review.json`, to forge an approval
  - files that a later agent in the same workspace reads
  - the workspace image, through bootstrap output
  - control-plane operations, through afakt's MCP server
- **Vectors:** prompt injection from `/context` and repository files, or from web results and tool output. From the guest, it can also attack the workload proxy that reads its bytes, or the VMM that emulates its devices.
- **Layers:** L2, L3, L4, L7, and across layers.
- **After a break-in:** in the workload proxy, it reads its own workload's traffic in the clear and sends requests as that workload. In the VMM, it has that workload's disks. It can't open other workloads' files or the worker's credentials. On Linux, only confinement separates it from the other VMMs, because they share one host account.
- **Why Critical:** afakt exists to run agents on untrusted text. Models don't separate instructions from data. The defenses are what the guest lacks, such as credentials, a network interface, or a push path, and what the host checks.

### TA2: Poisoned repository or toolchain

*Persona.* A dependency, bootstrap script, base image, harness release, Agent Client Protocol (ACP) adapter, or plugin that someone upstream tampered with.

- **Starts with:** code execution in builders and in each guest of the repository, before any prompt.
- **Targets:**
  - workspace images, which persist into later guests
  - the egress path and the harness configuration
  - bugs in the guest kernel, the workload proxy, and the VMM, to reach the host
  - model files and engines on the inference servers
  - the CI that signs afakt's own images
- **Vectors:**
  - repository bootstrap, which has egress during builds
  - repository harness settings that run before the first turn
  - a repository profile that tries to grant itself egress, root, or accounts
  - images that aren't pinned
- **Layers:** L2, L3, L4.

### TA3: Runaway agent

*Persona.* An honest model that loops, floods, or tries to “help” past its task.

- **Targets:** provider capacity and API spend, worker slots, disks, egress bandwidth, and the forge, through what a workflow posts.
- **Vectors:** tool loops with no bound and outputs with no size limit. It can also flood the gateway with requests or fill its disks. Containers started through the Docker socket can also keep running after the launch ends. A process that dials the host in a loop attacks the supervisor by accident.
- **Bounds in the design:** per-agent gateway limits and spend caps, guest-link stream classes, host-side caps, one guest connection at a time with a limit on dials, per-principal API rate limits, and the launch timeout.

### TA4: Network neighbor

*Persona.* A device or process with a network route to the server on the operator's network. It could be a compromised laptop or a misconfigured access rule, or a service on another host. Nobody but the operator uses that network (A1), so TA4 is never another person.

- **Starts with:** a network route to the server's listeners. The server authenticates the principal behind each API request. The route alone grants nothing.
- **Targets:**
  - stolen operator credentials, to launch agents or open a shell in a workload
  - the same credentials, used to read `/output` and transcripts or to replace a secret
  - the backing services, if they accept more than afakt's own services (A9)
  - the inference servers, which answer the afakt server and refuse others
- **Layers:** L4, L6, L7.

### TA5: Co-tenant on a host

*Persona.* Another process sharing a host account with the worker or the server.

- **Starts with:** whatever the shared account can do. On Linux that's a lot. Each VMM runs as the worker's account, so an unconfined process there can read, trace, and stop every one of them.
- **Targets:** the control sockets and their keys, along with the enrollment key. It can also go after the Open Container Initiative (OCI) image cache and local backing services. On Windows, the VM service's pipe is a target too.
- **What stops it:** the control key refuses a caller that can open a socket and nothing more. It doesn't stop a process that signals the supervisor or reads the key from the worker.
- **Why Low:** afakt's security boundary is the microVM. The host accounts that run the worker and server are on the trusted side of it, and agents run inside guests and nowhere else. TA5's targets still matter as ways out of a guest, so phase 6 covers them under TA1 and TA2.

### TA6: Internet attacker

- **Ways in:** the forge webhook route, plus previews and shares once the operator turns sharing on. The operator's own browser is a way in too, through script on a preview origin.

### TA7: Forge account takeover

*Persona.* Someone with a forge account, token, or app key that can push to a repository afakt builds.

- **Targets:**
  - a push that triggers a build with a hostile bootstrap
  - pull request and issue text that a reviewer agent reads
  - the default branch, whose images serve other commits
  - the release workflow and its secrets, since each host installs a release

### TA8 to TA10: Other actors

- **TA8 Provider-side failure.** A provider leaks prompts or sends them to the wrong place, or changes its limits. afakt controls what enters prompts and nothing past that.
- **TA9 Automated threats.** They matter once any listener is public. Scanners also find public repositories.
- **TA10 Nation-state.** afakt isn't a strategic target. Broad campaigns against open source supply chains could still affect it through TA2.

## Attack surface by actor

| Path ([phase 2](02-architecture.md#critical-paths)) | TA1 | TA2 | TA3 | TA4 | TA6 | TA7 |
| --- | --- | --- | --- | --- | --- | --- |
| Model request | yes | yes | yes | | | |
| Change out of a run | yes | yes | | | | yes |
| Launch admission | through the MCP server | | | stolen credentials | | |
| Guest egress | yes | yes | yes | | | |
| Workspace image | yes | yes | | | | yes |
| Secret capture | | | | stolen credentials | | |
| Release | through a merged pull request | yes | | | | yes |
| Guest text into operations | yes | yes | | | | |
| Virtual machine control | after a VMM break-in | after a VMM break-in | by flooding | | | |
| Agent into the control plane | yes | yes | yes | | | |

## Agentic considerations

- **Non-determinism** hides TA1. An injected step looks like ordinary variance, so review judges the output, never the run's account of itself.
- **Autonomy** lets TA1 and TA3 act at machine speed. Host-side controls and caps are the first defense, ahead of approvals.
- **Identity.** TA1 acts with its agent's identity and entitlements, and so does each process inside the guest. The server fixed those entitlements when it created the agent, so injection can't widen them.
- **Agent-to-agent.** TA1 in a maker can target the reviewer through the pull request it writes, and a later agent through the files it leaves.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
