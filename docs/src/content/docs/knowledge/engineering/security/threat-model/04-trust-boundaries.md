---
type: Threat Model
title: "Trust boundaries"
sidebar:
  order: 4
description: The trust zones of a local workload, the crossings between them, and the guarantees the host makes whatever the guest does.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-29"
---

# Phase 4: Trust boundaries

This phase follows MAESTRO's trust boundary analysis (playbook 06, phase 4).

![Trust zones and the crossings between them. The guest has crossings to the virtual machine process and the supervisor, and also to the afakt command. The afakt command has one to the supervisor and one to the image registry. From the supervisor, one leads to the server and one to the internet. Another one leads from the worker to the server. Beyond the computer, crossings also lead from the server to the model provider and GitHub's registry, and to the services for tokens and signatures. Agent runs cross from the server and the workers to the Temporal service. GitHub's webhooks cross from the internet to the server. If the user chose a telemetry collector, the afakt command has a crossing there too.](trust-zones.d2)

- [Trust zones](../zones/index.md): the parts that afakt trusts differently.
- [Boundaries](../boundaries/index.md): where data moves between zones, and what protects each place.
- [Host guarantees](../guarantees/index.md): what the host promises whatever the guest does.
- [Assumptions](../assumptions/index.md): what the model takes as true.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
