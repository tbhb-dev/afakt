---
type: Threat Model
title: "Threat register"
sidebar:
  order: 6
description: The threats found in afakt's destination design, with their ratings and the controls that answer them.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 6: Threat register

This phase follows MAESTRO's threat identification (playbook 06, phase 6). Once the operator confirms phases 1 to 5, a full pass runs per layer and across layers. Until then, these entries come from earlier work, and their ratings are provisional.

In the table, the ASI column gives each threat's number in the Agentic Security Initiative (ASI) threat taxonomy that the playbook uses. Severity and likelihood rate each threat with its controls in place.

## Entries

| ID | Threat | Layers | Actors | ASI | Severity | Likelihood | Controls |
| --- | --- | --- | --- | --- | --- | --- | --- |
| R1 | **Actions untraceable to their requester.** Nobody can trace an agent's actions back through the workflow run that asked for them to the operator or caller behind it | L5, L6 | TA4, TA1 | T8 | High | Unlikely | [C10](../controls/index.md#identity-and-entitlements), [C11](../controls/index.md#identity-and-entitlements), [C22](../controls/index.md#audit) |
| R2 | **Runaway per-token spend.** A runaway or injected agent runs up API-key charges | L1, L4 | TA3, TA1 | T4, T32 | High | Possible | [C5](../controls/index.md#credentials), [C18](../controls/index.md#limits) |
| R3 | **A leaked provider API key stays usable.** A key leaked from the secret store, a log or a backup works until it's rotated at the provider | L4, L6 | TA6, TA2 | T22, T9 | High | Possible | [C1](../controls/index.md#isolation), [C4](../controls/index.md#credentials), [C6](../controls/index.md#credentials) |
| R4 | **An approval taken from chat.** An agent quotes, forges, or misreads an approval and then acts on it | L6, L7 | TA1, TA3 | T9, T15 | High | Unlikely | [C12](../controls/index.md#identity-and-entitlements), [C13](../controls/index.md#identity-and-entitlements) |
| R5 | **A compromised agent keeps acting.** After it's found, it keeps working through later launches, or nothing stops everything at once | L6, L7 | TA1, TA2 | T13, T3 | High | Possible | [C12](../controls/index.md#identity-and-entitlements), [C21](../controls/index.md#containment) |
| R6 | **Entitlements too broad for one agent.** An agent's profile grants API or Model Context Protocol (MCP) operations it doesn't need, and an injected agent uses them | L3, L6, L7 | TA1, TA2 | T3, T2 | High | Possible | [C10](../controls/index.md#identity-and-entitlements), [C12](../controls/index.md#identity-and-entitlements), [C13](../controls/index.md#identity-and-entitlements), [C15](../controls/index.md#identity-and-entitlements) |
| R7 | **A guest takes over its workload proxy.** A bug in the code that reads guest bytes gives an attacker a process on the host | L4, L6 | TA1, TA2 | T11, T3 | High | Possible | [C28](../controls/index.md#host-processes), [C29](../controls/index.md#host-processes), [C30](../controls/index.md#host-processes) |
| R8 | **A guest escapes into its VMM.** A bug in the hypervisor or a virtual device gives an attacker the VMM's process on the host | L4 | TA1, TA2 | T11, T31 | High | Unlikely | [C1](../controls/index.md#isolation), [C31](../controls/index.md#host-processes), [C32](../controls/index.md#host-processes) |
| R9 | **Another host process drives a workload.** It reaches a control socket, then destroys, pauses, or takes over a virtual machine that isn't its own | L4, L6 | TA5, TA1 | T9, T3 | High | Unlikely | [C31](../controls/index.md#host-processes), [C32](../controls/index.md#host-processes) |
| R10 | **The Windows VM service gives away each virtual machine.** An attacker gets the privileged service to act on another workload or to use the attacker's settings | L4, L6 | TA1, TA2 | T3, T45 | High | Unlikely | [C26](../controls/index.md#supply-chain), [C33](../controls/index.md#host-processes) |
| R11 | **Confinement on macOS weakens unnoticed.** A macOS release changes what the deprecated sandbox rules mean, and the workload proxy runs with a gap | L4 | TA1, TA2 | T31 | High | Possible | [C34](../controls/index.md#host-processes) |
| R12 | **A stop or a quarantine fails.** A hostile guest hangs, floods, or crashes the host processes that would stop it | L4, L6 | TA1, TA2, TA3 | T13, T4 | High | Unlikely | [C21](../controls/index.md#containment), [C35](../controls/index.md#host-processes), [C36](../controls/index.md#host-processes) |
| R13 | **An inference server gives wrong answers or serves the wrong caller.** A tampered model file or engine changes results, or another host calls the server directly | L1, L4 | TA2, TA4 | T25, T43 | Medium | Possible | [C37](../controls/index.md#inference), [C38](../controls/index.md#inference) |

### R1: Actions untraceable to their requester

**Attack.** A caller with stolen operator credentials, or an injected agent acting through afakt's MCP server, starts work whose records identify an agent and nothing behind it. Nobody can then find its source.

**Controls.** The server authenticates the principal behind each API request (C10). An agent records who it acts for when the server creates it, and that never changes (C11). The audit ledger records each grant and credential use before it takes effect (C22).

**Residual.** Attribution inside one agent: its subagents share its identity, so telemetry can't tell them apart.

### R2: Runaway per-token spend

**Attack.** API keys bill per token, with no ceiling. A looping agent, or one that an attacker has injected with instructions, makes requests as fast as the provider allows them.

**Controls.** The gateway enforces a spend cap per API-key secret and refuses requests past it (C5). Per-agent request and token limits apply at the gateway (C18).

**Residual.** A key can go without a cap. With one, spend can still overshoot by one response for each open stream.

### R3: Leaked provider API keys stay usable

**Attack.** Someone reads a key from the secret store, a backup, a log line, or a provider error body, and uses it from outside afakt.

**Controls.** Keys stay out of guests (C1, C4). Logs don't contain keys, and the gateway redacts a key's masked form from error bodies (C6).

**Open.** Rotating, disabling and revoking a key at the provider isn't designed yet. Until then, replacing a secret in afakt leaves the old key valid at the provider.

### R4: Approvals taken from chat

**Attack.** An agent claims an approval exists or quotes one from elsewhere, or it reads a chat reply as one. It then acts on it.

**Controls.** An approval is a record bound to the exact action, and the server checks it when the action runs (C13). It satisfies a condition in the agent's entitlements and never adds one (C12). A guest's claims never permit a host action (G10).

### R5: Compromised agents keep acting

**Attack.** After the operator finds a compromised agent, it keeps working through its resumes and retries. Or the operator needs to stop a group of compromised agents at once.

**Controls.** Revoking an agent revokes all its launches, because they share one identity and one set of entitlements (C12). Quarantine severs a workload (C21). The guest has no say. An alarm can narrow an agent's entitlements without ending its launch (C12).

**Open.** The design lacks a system-wide stop. Such a stop would refuse new launches and sever each running workload at once.

### R6: Entitlements too broad for one agent

**Attack.** An injected agent calls the REST API through `af`, or afakt's MCP server, using operations its profile granted but its task doesn't need. Long-running agents are the main target. They keep broad grants for days and read untrusted text the whole time.

**Controls.** The agent acts as itself, within its entitlements (C10, C15). The server fixes those entitlements when it creates the agent, and they can narrow but never widen (C12). Sensitive operations need an approval bound to the exact action (C13).

**Residual.** Entitlements don't change until the agent ends. A grant that's too broad stays too broad until the operator revokes or narrows the agent. Profiles need least-privilege defaults, and long-running agents need the narrowest grants that let them work.

### R7: Workload proxy taken over by its guest

**Attack.** The workload proxy has a parsing bug. An injected agent finds it. With a crafted HTTP/2 frame or JSON-RPC message, the agent gets its own code to run in that process, on the host side of the microVM.

**Controls.** The workload proxy is a separate process from the supervisor, which stores the keys and controls the virtual machine. Each credential in the workload proxy stops working when its workload ends (C28). It can't open a file, a socket, or a program, and it has a memory limit (C29). The supervisor copies bytes to it and never passes a socket. The supervisor also applies the deny list and dials, so a request for a denied address fails there (C30).

**Residual.** The attacker reads its own workload's traffic in the clear, and sends requests over the supervisor link as that workload until it ends. On macOS and Windows, nothing caps the number of threads. On Windows, the process can also write its own temporary folder and read some system files.

### R8: VMM taken over by its guest

**Attack.** Guest root exploits the hypervisor or a virtual device, and now runs code in the VMM's process on the host. The other workloads are next.

**Controls.** Each workload has its own VMM, with its own disks and nobody else's (C1). Confinement limits the VMM to those files. It can't use the network or start another program (C31). The control sockets and their keys sit where a VMM can't open them (C32).

**Residual.** On Linux, each VMM runs as the worker's account, so confinement is all that separates them. One layer alone, `bubblewrap`, stops `cloud-hypervisor` from making new user namespaces. A separate account per virtual machine would need a root helper, which the design leaves out. No spike has attacked Apple's VM process or the Windows one from inside.

### R9: Workload driven by another host process

**Attack.** A process on the worker host connects to a workload's control socket. It claims a newer generation, and destroys the virtual machine or takes it over.

**Controls.** Each caller has to prove it has that workload's random key (C32). A VMM that a guest took over can't reach a control socket at all (C31).

**Residual.** The key doesn't stop a process of the worker's own account that signals the supervisor or reads the key from the worker. That account runs nothing untrusted (IT3).

### R10: Windows VM service turned against its host

**Attack.** Windows gives a program rights over each virtual machine or none, so afakt puts those rights in one privileged service. From a supervisor it controls, an attacker sends that service requests for another workload's virtual machine, or for settings of its own.

**Controls.** Before it reads a request, the service checks the caller's account. Requests contain a verb and a workload ID, plus a memory size. Paths and settings come from the service itself. It ties a virtual machine to the supervisor that asked for it, and logs refusals too (C33). An administrator installs it from a verified release (C26).

**Residual.** The service also checks which program calls it, but that check isn't a boundary. A bug in the service itself would expose each virtual machine on the host.

### R11: macOS confinement weakened unnoticed

**Attack.** Apple changes the deprecated sandbox interface in a macOS release. A rule that used to deny something now allows it, and a guest that takes over the workload proxy finds the gap.

**Controls.** The workload proxy tests its own confinement at each start, and exits if a forbidden action works. A hostile program runs the full list of attacks on each macOS version before a worker may use it. If either test fails, workloads stop on that Mac. afakt doesn't fall back to a weaker mode (C34).

**Residual.** The self-check covers part of the list, and the full list runs in CI alone. If Apple removes the interface, workloads stop on that Mac.

### R12: Stop or quarantine that fails

**Attack.** At the moment the operator acts, a hostile guest floods the workload proxy or crashes it, so that no process acts on the request. Or it dials the host in a loop until the supervisor runs out of sockets.

**Controls.** Quarantine sets its latch before anything else, and from then on the host refuses each new connection from the guest (C21). Nobody asks the guest or the VMM: the supervisor destroys or pauses the virtual machine itself. The worker gives it one second to answer, then stops the supervisor and the virtual machine together (C35). A dial loop fails. The host limits how often a guest may dial, and accepts one connection at a time, only with the workload's own proof (C36).

**Residual.** If the workload proxy crashes before the supervisor sets the latch, the supervisor destroys the virtual machine and nothing remains to inspect. A request from the server goes through the worker, and waits if it's down. Until the worker is back, the lease bounds the workload.

### R13: Inference server with wrong answers or the wrong caller

**Attack.** Someone tampers with a model file or an engine image, and the answers change without an error. Or a host on the operator's network calls an inference server directly, around the server's policy and records.

**Controls.** Inference servers accept the afakt server's certificate and refuse others (C37). Each one loads model files at pinned revisions with checked hashes, and each model has to answer known inputs before it serves (C38).

**Residual.** Known inputs catch a broken model. A subtle bias can pass them.

## Not registered

- **Subagents share their agent's identity.** The guest is one trust zone, so this limits attribution inside one agent (R1, residual) and isn't a threat of its own.
- **Root inside the guest.** Through Docker or its profile, an agent can run as root in its VM. No guarantee rests on anything inside the guest. Root there matters to this model as a step toward a way out of the guest, and not for its own sake.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
