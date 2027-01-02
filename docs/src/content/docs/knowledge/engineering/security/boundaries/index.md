---
type: Threat Model
title: "Boundaries"
sidebar:
  label: Overview
  order: 0
description: "Where data moves between the trust zones of a local workload and the server, and what protects each place."
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-29"
---

# Boundaries

The guest crosses [TB2](guest-to-supervisor.md) and [TB3](guest-to-terminal.md) into processes that have all the user's rights. Neither process has a sandbox. [TB13](webhook-sender-to-server.md) takes requests from others into the server.

| ID | Boundary | From | To | Protected by |
| --- | --- | --- | --- | --- |
| [TB1](guest-to-virtual-machine-process.md) | Guest to the virtual machine process | [Z1](../zones/guest.md) | [Z2](../zones/virtual-machine-process.md) | [C1](../controls/one-machine-per-workload.md), [C2](../controls/short-device-list.md) |
| [TB2](guest-to-supervisor.md) | Guest to supervisor | [Z1](../zones/guest.md) | [Z3](../zones/user-account.md) | [C4](../controls/one-kind-of-guest-request.md), [C5](../controls/one-connection-per-boot.md), [C6](../controls/guest-message-limits.md) |
| [TB3](guest-to-terminal.md) | Guest to `afakt` and the terminal | [Z1](../zones/guest.md) | [Z3](../zones/user-account.md) | [C6](../controls/guest-message-limits.md) |
| [TB4](local-process-to-supervisor.md) | Local process to supervisor | [Z3](../zones/user-account.md) | [Z3](../zones/user-account.md) | [C7](../controls/control-key.md) |
| [TB5](command-to-registry.md) | `afakt` to the registry | [Z3](../zones/user-account.md) | [Z4](../zones/image-registry.md) | [C10](../controls/image-digests.md) |
| [TB6](supervisor-to-server.md) | Supervisor to the server | [Z3](../zones/user-account.md) | [Z3](../zones/user-account.md) | None |
| [TB7](server-to-model-provider.md) | Server to the model provider | [Z3](../zones/user-account.md) | [Z5](../zones/model-provider.md) | [C12](../controls/credential-in-the-server.md) |
| [TB8](supervisor-to-internet.md) | Supervisor to the internet | [Z3](../zones/user-account.md) | [Z6](../zones/internet.md) | [C14](../controls/public-addresses-only.md) |
| [TB9](server-to-registry.md) | Server to the registry | [Z3](../zones/user-account.md) | [Z4](../zones/image-registry.md) | [C15](../controls/private-image-signature.md), [C16](../controls/packages-token-stays-with-github.md) |
| [TB10](server-to-signature-services.md) | Server to the token and signature services | [Z3](../zones/user-account.md) | [Z7](../zones/signature-services.md) | [C15](../controls/private-image-signature.md), [C16](../controls/packages-token-stays-with-github.md) |
| [TB11](command-to-telemetry-collector.md) | `afakt` to the telemetry collector | [Z3](../zones/user-account.md) | [Z8](../zones/telemetry-collector.md) | [C13](../controls/telemetry-off-by-default.md) |
| [TB12](server-and-workers-to-temporal.md) | Server and workers to Temporal | [Z3](../zones/user-account.md) | [Z9](../zones/temporal-service.md) | None |
| [TB13](webhook-sender-to-server.md) | Webhook sender to the server | [Z6](../zones/internet.md) | [Z3](../zones/user-account.md) | [C19](../controls/webhook-signature.md) |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
