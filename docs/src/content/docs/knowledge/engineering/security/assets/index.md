---
type: Threat Model
title: "Assets"
sidebar:
  label: Overview
  order: 0
description: "What a local workload and the webhook route handle, where each asset is stored and sent, and when afakt destroys it."
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-29"
---

# Assets

This part follows MAESTRO's asset flow analysis (playbook 06, phase 5).

| ID | Asset | Class | Crosses | Controls |
| --- | --- | --- | --- | --- |
| [AF1](user-files-and-credentials.md) | The user's files and credentials | Restricted | None | [C8](../controls/minimal-supervisor-environment.md) |
| [AF2](control-key.md) | Control key | Confidential | [TB4](../boundaries/local-process-to-supervisor.md) | [C7](../controls/control-key.md) |
| [AF3](workload-disks.md) | Workload disks | Internal | [TB1](../boundaries/guest-to-virtual-machine-process.md) | [C3](../controls/separate-disks.md) |
| [AF4](commands-and-output.md) | Commands and output | Internal | [TB2](../boundaries/guest-to-supervisor.md), [TB3](../boundaries/guest-to-terminal.md) | [C6](../controls/guest-message-limits.md), [C7](../controls/control-key.md) |
| [AF5](guest-images.md) | Guest images | Internal | [TB5](../boundaries/command-to-registry.md) | [C10](../controls/image-digests.md) |
| [AF6](supervisor-log.md) | Supervisor log | Internal | None | [C7](../controls/control-key.md) |
| [AF7](boot-key.md) | Key of a boot | Confidential | [TB2](../boundaries/guest-to-supervisor.md) | [C5](../controls/one-connection-per-boot.md) |
| [AF8](model-credential.md) | Model credential | Restricted | [TB7](../boundaries/server-to-model-provider.md) | [C12](../controls/credential-in-the-server.md) |
| [AF9](model-requests.md) | Model requests and answers | Confidential | [TB2](../boundaries/guest-to-supervisor.md), [TB6](../boundaries/supervisor-to-server.md), [TB7](../boundaries/server-to-model-provider.md) | [C4](../controls/one-kind-of-guest-request.md) |
| [AF10](connection-log.md) | Log of a workload's connections | Internal | None | [C4](../controls/one-kind-of-guest-request.md) |
| [AF11](packages-token.md) | GitHub packages token | Restricted | [TB9](../boundaries/server-to-registry.md), [TB10](../boundaries/server-to-signature-services.md) | [C16](../controls/packages-token-stays-with-github.md) |
| [AF12](repository-copy.md) | Copy of a repository | Confidential | [TB2](../boundaries/guest-to-supervisor.md), [TB6](../boundaries/supervisor-to-server.md) | [C3](../controls/separate-disks.md), [C18](../controls/only-the-checked-out-commit.md) |
| [AF13](agent-run-history.md) | Prompts and results of agent runs | Confidential | [TB12](../boundaries/server-and-workers-to-temporal.md) | None |
| [AF14](webhook-secret.md) | Webhook secret | Confidential | None | [C19](../controls/webhook-signature.md) |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
