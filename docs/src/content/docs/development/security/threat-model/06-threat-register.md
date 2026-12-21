---
type: Threat Model
title: "Threat register"
sidebar:
  order: 6
description: The threats found in afakt's destination design, with their ratings and the controls that answer them.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-20"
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

### R1: Actions untraceable to their requester

**Attack.** A caller with stolen operator credentials, or an injected agent acting through afakt's MCP server, starts work whose records identify an agent and nothing behind it. Nobody can then find its source.

**Controls.** The server authenticates the principal behind each API request (C10). An agent records who it acts for when the server creates it, and that never changes (C11). The audit ledger records each grant and credential use before it takes effect (C22).

**Residual.** Attribution inside one agent: its subagents share its identity, so telemetry can't tell them apart.

### R2: Runaway per-token spend

**Attack.** API keys bill per token, with no ceiling. A looping agent, or one that an attacker has injected with instructions, makes requests as fast as the provider allows them.

**Controls.** The gateway enforces a spend cap per API-key secret and refuses requests past it (C5). Per-agent request and token limits apply at the gateway (C18).

**Residual.** The cap follows the provider's usage reports. These lag. A burst can overshoot the cap before the next report arrives.

### R3: A leaked provider API key stays usable

**Attack.** Someone reads a key from the secret store, a backup, a log line, or a provider error body, and uses it from outside afakt.

**Controls.** Keys stay out of guests (C1, C4). Logs don't contain keys, and the gateway redacts a key's masked form from error bodies (C6).

**Open.** Rotating, disabling and revoking a key at the provider isn't designed yet. Until then, replacing a secret in afakt leaves the old key valid at the provider.

### R4: An approval taken from chat

**Attack.** An agent claims an approval exists or quotes one from elsewhere, or it reads a chat reply as one. It then acts on it.

**Controls.** An approval is a record bound to the exact action, and the server checks it when the action runs (C13). It satisfies a condition in the agent's entitlements and never adds one (C12). A guest's claims never permit a host action (G10).

### R5: A compromised agent keeps acting

**Attack.** After the operator finds a compromised agent, it keeps working through its resumes and retries. Or the operator needs to stop a group of compromised agents at once.

**Controls.** Revoking an agent revokes all its launches, because they share one identity and one set of entitlements (C12). Quarantine severs a workload (C21). The guest has no say. An alarm can narrow an agent's entitlements without ending its launch (C12).

**Open.** The design lacks a system-wide stop. Such a stop would refuse new launches and sever each running workload at once.

### R6: Entitlements too broad for one agent

**Attack.** An injected agent calls the REST API through `af`, or afakt's MCP server, using operations its profile granted but its task doesn't need. Long-running coordination agents are the main target. They keep broad grants for days and read untrusted text the whole time.

**Controls.** The agent acts as itself, within its entitlements (C10, C15). The server fixes those entitlements when it creates the agent, and they can narrow but never widen (C12). Sensitive operations need an approval bound to the exact action (C13).

**Residual.** Entitlements don't change until the agent ends. A grant that's too broad stays too broad until the operator revokes or narrows the agent. Profiles need least-privilege defaults, and coordination agents need the narrowest grants that let them work.

## Not registered

- **Subagents share their agent's identity.** The guest is one trust zone, so this limits attribution inside one agent (R1, residual) and isn't a threat of its own.
- **Root inside the guest.** Through Docker or its profile, an agent can run as root in its VM. No guarantee rests on anything inside the guest. Root there matters to this model as a step toward a way out of the guest, and not for its own sake.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
