---
type: Threat Model
title: "Business context"
sidebar:
  order: 1
description: What afakt is for, who operates and uses it, its criticality, the data it handles, the security requirements in its design, its risk appetite and the assumptions the model rests on.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 1: Business context

This phase follows MAESTRO's business context analysis (playbook 06, phase 1).

## Summary

| Field | Value |
| --- | --- |
| Application | afakt |
| Business domain | Software delivery: a factory that runs AI coding agents and keeps the record of their work |
| Data classification | Restricted. afakt stores the operator's model subscription sign-ins and provider API keys. It also stores a forge write token, a commit signing key, and its own certificate authority keys |
| Regulatory requirements | None (assumption A4) |
| Criticality | High. Each agent run the operator makes goes through afakt, including the loop that makes, reviews, fixes, and merges pull requests |
| User base | One operator, plus the operator's workflows and agents. The design includes signed-in users, invited guests, and public previews, all off by default |
| Agent type | Multi-agent. Makers, reviewers, and alarm responders each run as their own agent |
| Autonomy level | Fully autonomous inside a guest. Harnesses run unattended with their own sandboxes off. Each step that leaves a guest runs on the host side, such as a commit, a push, a pull request, or a review |
| Analysis depth | Full: business-critical, Restricted data, full autonomy, and multi-agent |

## Business function

afakt coordinates agent work and keeps the record of it. It runs agent harnesses, such as Claude Code, Codex, and agy, in single-use microVMs on enrolled workers. The operator uses it for their agent work.

## Criticality and impact

- **Compromise.** afakt stores the credentials that spend the operator's model subscriptions and API budgets and write to the forge. A compromised server could spend each subscription and run up per-token charges on each API key. It could also push signed commits and reach the operator's private network.
- **Downtime.** Agent work stops until afakt is back.
- **What limits the damage:** afakt serves one operator on a private network and gives each workload its own microVM. Guests don't get forge or provider credentials.
- **Service level.** The operator hasn't set one. The design runs the server with high availability.

## Data sensitivity

| Class | Data |
| --- | --- |
| Restricted | Provider sign-in tokens, provider API keys, provider usage credentials, forge write and read tokens, the commit signing key, the CA root and intermediate keys, workspace disk keys, worker enrollment keys, workload control keys |
| Confidential | Private repository source in workspaces, patches, `/output`, prompts, `/context` and `/input`, session transcripts, and archives |
| Internal | Agent profiles, launch records, telemetry, alarm and fault records, secret metadata |
| Personal, minimal | A user record keeps the forge's numeric user ID and login. It doesn't keep a name, email address, or avatar |

Personal data can still arrive by accident. The provider shows account details at sign-in, and prompts, repositories, and transcripts can contain anything.

## Stakeholders

| Role | Who |
| --- | --- |
| Operator | The one person who runs afakt and keeps its reserved authority: approvals, the means to stop agents, and secrets |
| Callers | The operator's workflows, through the `afakt` command and the API |
| Agents | Makers, reviewers, and alarm responders, each its own agent with its own identity |
| Responder of last resort | The operator, when no agent responder can handle an alarm |

## Security requirements from the design

- **The microVM is the security boundary.** afakt trusts nothing in a guest, the guest's kernel and init process included. A finding matters if it's a way out of the guest. That means a way to the host or to another guest, or to a credential or authority that afakt didn't give the agent.
- **The host side expects a break-in.** The process that reads the guest's bytes has no rights of its own. afakt also confines the VMM, the process that runs the virtual machine. From either one, an attacker can't open another workload's files or sockets. A guest that takes one over gains its own workload's traffic in the clear, and little else.
- **afakt hardens the guest, but that hardening isn't a boundary.** It keeps an agent from damaging its own run by accident, and it slows and exposes a malicious one. No guarantee rests on it.
- **The server fixes an agent's entitlements when it creates the agent.** Revocation, alarms, and policy changes can narrow them later, and nothing can widen them. A guest boot runs one agent, or none, until the guest stops.
- **The gateway serves subscription sign-ins and provider API keys alike.** It uses the operator's captured sign-ins and keys, and keeps both out of guests. API keys bill per token. The gateway enforces a spend cap per key.
- **Guests don't get credentials or a push path.** The host makes each commit that leaves, from its own copy of the repository.

## Risk appetite

- **Accepted:** full autonomy inside a guest, including root in the VM. A guest contains nothing of value beyond its own workspace.
- **Accepted:** internet egress from guests after a fixed deny list, where an agent's profile allows it. Repository source in a guest can leave that way. Profiles that need confidentiality narrow egress.
- **Accepted:** each virtual machine on a Linux worker runs under the worker's own host account, without root. The operator runs nothing untrusted under that account.
- **Accepted:** macOS confinement rests on a sandbox interface that Apple has deprecated. If it stops working, workloads stop on that Mac.
- **Hard limits:** credentials stay out of guests, and the host makes each push. The operator turns sharing on before any public listener opens.

## Agentic considerations

- **Non-determinism.** A separate reviewer agent judges a run's output before it merges. afakt doesn't trust one run's variance on its own.
- **Autonomy.** The operator accepts full autonomy inside the guest, because a guest contains nothing of value. Authority outside the guest stays with workflows and the operator.
- **Identity.** Each agent has its own identity, and each action records who the agent acts for.
- **Agent-to-agent.** Agents have no direct channel. They meet through artifacts that a workflow passes between them, and no other way.

## Assumptions

| ID | Assumption | Impact if wrong |
| --- | --- | --- |
| A1 | afakt has one human user, the operator | Other people could act as the operator, and attribution would need per-person identity sooner |
| A2 | The operator's network is private to the operator's devices and services | Others could reach its listeners |
| A3 | The repositories afakt runs on belong to the operator | Third-party repository content raises the stakes of injection and exfiltration. Third-party content still arrives through dependencies, toolchains, and fetched pages (TA2) |
| A4 | No customer or regulated data enters workspaces or prompts | Regulatory scope applies |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
