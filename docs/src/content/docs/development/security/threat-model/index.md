---
type: Threat Model
title: afakt threat model
sidebar:
  label: Overview
  order: 0
description: What afakt's threat model covers, the method behind it, and how far each phase has got.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# afakt threat model

## Scope

The model covers the `create`, `exec`, `shell`, and `delete` commands of `afakt workload --local` on a Mac. That includes the `afakt` command, the `afakt-workload` supervisor, the virtual machine, the guest, and the images it boots from.

The afakt server, its workers, and the Linux launcher are out of scope, and so are the parts of macOS that afakt doesn't rely on.

## Method

The model follows the Open Worldwide Application Security Project (OWASP) [MAESTRO Threat Modeling Playbook](https://github.com/agentic-threat-modeling/MAESTRO) v1.0.0. The playbook's decision tree gives **Lightweight** depth, because each of its five questions gets a no:

| Question | Answer |
| --- | --- |
| Is it business-critical or related to safety? | No. A person starts a local workload by hand, and nothing depends on it |
| Does it process Confidential or Restricted data? | No. afakt doesn't copy files or credentials into a guest. The guest gets the commands and input that the user types |
| Is it externally facing? | No. A local workload doesn't listen on a network |
| Does it run with full autonomy? | No. The user starts each command |
| Is it multi-agent? | No. afakt doesn't run agents in a local workload |

Lightweight depth can skip phases 3 to 5. This model includes short versions of them, because the boundary between guest and host is what afakt promises.

## Phases

| Phase | Page | State |
| --- | --- | --- |
| 1 Business context | [Business context](01-business-context.md) | Drafted |
| 2 Architecture | [Architecture](02-architecture.md) | Drafted |
| 3 Threat actors | [Threat actors](03-threat-actors.md) | Drafted |
| 4 Trust boundaries | [Trust boundaries](04-trust-boundaries.md) | Drafted |
| 5 Asset flows | [Asset flows](05-asset-flows.md) | Drafted |
| 6 Threat identification | [Threat register](06-threat-register.md) | Drafted |
| 7 Risk assessment | [Threat register](06-threat-register.md) | Provisional ratings |
| 8 Code validation | [Controls](../controls/) | Each control read in the code, with the tests that check it |
| 9 Mitigation | [Controls](../controls/) | Drafted |
| 10 Monitoring and review | | Not started |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
