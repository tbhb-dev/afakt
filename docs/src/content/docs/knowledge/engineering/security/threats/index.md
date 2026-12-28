---
type: Threat Model
title: "Threats"
sidebar:
  label: Overview
  order: 0
description: "The threats to local workloads, with their ratings and the controls that mitigate them."
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-28"
---

# Threats

This part follows MAESTRO's threat identification (playbook 06, phase 6). Severity and likelihood rate each threat with its controls in place, and the playbook's matrix gives the risk. The ratings are provisional.

On each page, **Taxonomy** gives the threat's number in the Agentic Security Initiative (ASI) threat taxonomy that the playbook uses.

| ID | Threat | Severity | Likelihood | Risk | Controls |
| --- | --- | --- | --- | --- | --- |
| [R1](host-process-takeover.md) | Host process taken over by a guest | Critical | `Unlikely` | High | [C4](../controls/one-kind-of-guest-request.md), [C5](../controls/one-connection-per-boot.md), [C6](../controls/guest-message-limits.md), [C8](../controls/minimal-supervisor-environment.md) |
| [R2](virtual-machine-process-takeover.md) | Virtual machine process taken over by a guest | High | `Unlikely` | Medium | [C1](../controls/one-machine-per-workload.md), [C2](../controls/short-device-list.md), [C3](../controls/separate-disks.md) |
| [R3](misleading-terminal-output.md) | Misleading terminal output from a guest | Medium | `Likely` | High | None |
| [R4](unpublished-image.md) | Image that afakt's CI didn't publish | Medium | `Possible` | Medium | [C10](../controls/image-digests.md), [C15](../controls/private-image-signature.md) |
| [R5](control-from-another-account.md) | Workload controlled from another account | Medium | `Unlikely` | Low | [C7](../controls/control-key.md) |
| [R6](host-exhaustion.md) | Computer exhausted by workloads | Low | `Likely` | Medium | [C11](../controls/fixed-machine-size.md) |
| [R7](delayed-stop.md) | Stop delayed by a guest | Low | `Possible` | Low | [C9](../controls/stop-without-the-guest.md) |
| [R8](data-sent-out-by-a-guest.md) | Data sent out by a guest | High | `Possible` | High | [C18](../controls/only-the-checked-out-commit.md) |
| [R9](model-credential-misuse.md) | Model credential misused | Medium | `Likely` | High | [C12](../controls/credential-in-the-server.md), [C13](../controls/private-model-socket.md) |
| [R10](attacks-on-other-computers.md) | Attacks on other computers by a guest | Medium | `Possible` | Medium | [C14](../controls/public-addresses-only.md) |
| [R11](packages-token-misuse.md) | GitHub packages token misused | Medium | `Unlikely` | Low | [C16](../controls/packages-token-stays-with-github.md) |
| [R12](repository-code-on-the-host.md) | Code from a repository run on the computer | Critical | `Unlikely` | High | [C17](../controls/no-programs-from-a-repository.md) |
| [R13](telemetry-read-by-others.md) | Telemetry read by others | Low | `Unlikely` | Low | [C19](../controls/telemetry-off-by-default.md) |
| [R14](agent-runs-through-temporal.md) | Agent runs started, read, or faked through Temporal | Medium | `Possible` | Medium | None |
| [R15](web-ui-used-by-others.md) | Web UI used by others | Low | `Possible` | Low | None |

## Not registered

- **Root inside the guest.** No guarantee rests on anything inside the guest. Root there matters as a step toward [R1](host-process-takeover.md) or [R2](virtual-machine-process-takeover.md).
- **Other processes of the user's account.** They can read a workload's key and stop its supervisor. The server also takes their model requests. It starts agents for them too, and returns the results. A workload doesn't add to what they can do, because they already have the user's rights.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
