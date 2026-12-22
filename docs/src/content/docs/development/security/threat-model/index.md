---
type: Threat Model
title: afakt threat model
sidebar:
  label: Overview
  order: 0
description: How afakt's threat model works, what it covers, and how far each phase has got.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# afakt threat model

## Method

The model follows the Open Worldwide Application Security Project (OWASP) [MAESTRO Threat Modeling Playbook](https://github.com/agentic-threat-modeling/MAESTRO) v1.0.0. MAESTRO models agentic systems in seven layers, from foundation models up to the agent ecosystem, and adds threats that cross layers. Its decision tree gives **Full** depth, because afakt is business-critical to its operator and handles Restricted data. Autonomous agents also run side by side.

The analysis adds STRIDE and attack trees:

- **STRIDE per element** before the layer analysis, so that the analysis also finds the usual threats to the server and its links.
- **Attack trees** on every Critical and High threat. Each tree ends in breaking one of the [host guarantees](04-trust-boundaries.md#host-guarantees).

Threats map to the playbook's agentic threat taxonomy (the `T` numbers in the register).

## Scope

The model judges afakt's destination design, not a release. It covers the afakt server, its workers, the inference servers, the guest of each workload with everything in it, and the host processes behind that guest. It also covers the links out to model providers and the forge, and in from the operator's clients. It doesn't cover the hosts' own operating systems beyond what afakt configures, or how others might run a fork of afakt.

## Phases

| Phase | Page | State |
| --- | --- | --- |
| 1 Business context | [Business context](01-business-context.md) | Drafted |
| 2 Architecture | [Architecture](02-architecture.md) | Drafted |
| 3 Threat actors | [Threat actors](03-threat-actors.md) | Drafted |
| 4 Trust boundaries | [Trust boundaries](04-trust-boundaries.md) | Drafted |
| 5 Asset flows | [Asset flows](05-asset-flows.md) | Drafted |
| 6 Threat identification | [Threat register](06-threat-register.md) | First entries |
| 7 Risk assessment | | Not started |
| 8 Code validation | | Not started |
| 9 Mitigation | [Controls](../controls/) | Started |
| 10 Monitoring and review | | Not started |

The operator confirms phases 1 to 5 before the full phase 6 pass runs.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
