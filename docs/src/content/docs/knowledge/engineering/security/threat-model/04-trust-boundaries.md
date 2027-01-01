---
type: Threat Model
title: "Trust boundaries"
sidebar:
  order: 4
description: The trust zones of a local workload, the boundaries between them, and the guarantees the host makes whatever the guest does.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2027-01-01"
---

# Phase 4: Trust boundaries

This phase follows MAESTRO's trust boundary analysis (playbook 06, phase 4).

![Trust zones and the boundaries between them. Between the guest and the host, there are boundaries with the virtual machine process, the supervisor, and the afakt command. That command has one with the supervisor and one with the image registry. From the supervisor, one leads to the server and one to the internet. Another one leads from the worker to the server. Beyond the computer, the server has boundaries with the model provider and GitHub's registry, and with the services for tokens and signatures. Agent runs go from the server and the workers to the Temporal service. GitHub's webhooks go from the internet to the server. If the user chose a telemetry collector, the afakt command, the server, and the worker have a boundary there too.](trust-zones.d2)

- [Trust zones](../zones/index.md): the parts that afakt trusts differently.
- [Boundaries](../boundaries/index.md): where data moves between zones, and what protects each place.
- [Host guarantees](../guarantees/index.md): what the host promises whatever the guest does.
- [Assumptions](../assumptions/index.md): what the model takes as true.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
