---
type: Threat Model
title: "Trust zones"
sidebar:
  label: Overview
  order: 0
description: "The parts of a local workload that afakt trusts differently."
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-28"
---

# Trust zones

Everything inside a zone has the same trust. Data that moves between zones crosses a [boundary](../boundaries/index.md).

| ID | Zone | Trust |
| --- | --- | --- |
| [Z1](guest.md) | Guest | Untrusted |
| [Z2](virtual-machine-process.md) | Virtual machine process | Lost once a guest escapes |
| [Z3](user-account.md) | The user's account | Trusted |
| [Z4](image-registry.md) | GitHub's container registry | External |
| [Z5](model-provider.md) | Model provider | External |
| [Z6](internet.md) | Internet | External |
| [Z7](signature-services.md) | The token and signature services | External |
| [Z8](telemetry-collector.md) | Telemetry collector | External |
| [Z9](temporal-service.md) | Temporal service | External |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
