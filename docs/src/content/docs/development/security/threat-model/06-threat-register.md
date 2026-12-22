---
type: Threat Model
title: "Threat register"
sidebar:
  order: 6
description: The threats to local workloads, with their ratings and the controls that answer them.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 6: Threat register

This phase follows MAESTRO's threat identification (playbook 06, phase 6). The ASI column gives each threat's number in the Agentic Security Initiative (ASI) threat taxonomy that the playbook uses. Severity and likelihood rate each threat with its controls in place, and the playbook's matrix gives the risk. The ratings are provisional.

| ID | Threat | Layer | Actors | ASI | Severity | Likelihood | Risk | Controls |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| R1 | **A guest takes over a host process that reads its data.** The supervisor and `afakt` both have the user's full rights | L4 | TA1, TA2 | T11, T3 | Critical | `Unlikely` | High | [C4](../controls/index.md#guest-connection), [C5](../controls/index.md#guest-connection), [C6](../controls/index.md#guest-connection), [C8](../controls/index.md#host-processes) |
| R2 | **A guest escapes into Apple's virtual machine process** | L4 | TA1, TA2 | T11, T31 | High | `Unlikely` | Medium | [C1](../controls/index.md#isolation), [C2](../controls/index.md#isolation), [C3](../controls/index.md#isolation) |
| R3 | **Guest output controls the user's terminal** | L4, L7 | TA1, TA2 | T15 | Medium | `Likely` | High | None |
| R4 | **A workload boots an image that afakt's CI didn't publish** | L4, L6 | TA2 | T13 | Medium | `Possible` | Medium | [C10](../controls/index.md#images) |
| R5 | **Another account on the Mac controls a workload** | L4, L6 | TA4 | T9, T3 | Medium | `Unlikely` | Low | [C7](../controls/index.md#host-processes) |
| R6 | **Workloads use up the Mac** | L4 | TA1, TA3 | T4, T33 | Low | `Likely` | Medium | [C11](../controls/index.md#limits) |
| R7 | **A guest delays its own stop** | L4 | TA1 | T4 | Low | `Possible` | Low | [C9](../controls/index.md#host-processes) |

## R1: Host process taken over by a guest

**Attack.** Code in the guest becomes root and replaces the guest's side of the connection. It then sends crafted bytes to find a bug in a process on the Mac. The supervisor reads the stream protocol, the answers during the boot, and the requests for image parts. `afakt` reads the output frames of each command.

**Controls.** The guest gets one connection for each boot (C5). Each frame has a size limit, checked before the host allocates memory for it, and the number of open requests has a limit too (C6). The supervisor answers one kind of request, for image parts that it looks up by digest (C4). Its environment contains none of the user's tokens (C8).

**Residual.** Neither process has a sandbox. One exploitable bug gives an attacker the user's account, including the files, the credentials, and each other workload. The likelihood is low because the code that reads guest bytes is small and written in Go, which rules out most memory errors. No fuzz test or hostile guest exercises that code.

## R2: Virtual machine process taken over by a guest

**Attack.** Guest root exploits the hypervisor or one of the emulated devices, and runs code in Apple's virtual machine process.

**Controls.** macOS runs that process in a sandbox, and each workload has its own (C1). A short device list leaves less to attack (C2). The process gets the disks of its own workload, plus the system disk, which is read-only (C3).

**Residual.** Apple defines the sandbox and doesn't document it. afakt doesn't add confinement of its own. No test attacks the process from inside.

## R3: Terminal controlled by guest output

**Attack.** A program in the guest sends control sequences in its output. `exec` and `shell` write that output to the user's terminal unchanged, and error messages from the guest get there the same way. The effect depends on the terminal. Some terminals let a sequence write to the clipboard, and most let one hide or rewrite text on the screen. The user then pastes a command they didn't copy, or believes false output.

**Controls.** None. An interactive shell needs control sequences to work, so `shell` has to pass them. `exec` passes them too, even for a command that has no terminal of its own.

**Residual.** What an attacker can do depends on the user's terminal and its settings.

## R4: Image that afakt's CI didn't publish

**Attack.** Someone gets write access to afakt's image repositories, or to the account behind them, and moves the `latest` tag to an image of their own. Each `create` after that boots their kernel and system disk.

**Controls.** `afakt` resolves `latest` to a digest. It then checks each part of what it downloads against that digest, and checks the cached copy again before each boot (C10).

**Residual.** The digest comes from the same registry as the image. It shows that the download is complete, and doesn't show who published it. CI signs the images, and `afakt` doesn't check the signature. The image controls the guest. To get from there to the Mac, the attacker still needs R1, R2, or R3. A shorter way is a bug in `oras`, `jq`, or `tar`, which read the publisher's files with the user's rights.

## R5: Workload controlled from another account

**Attack.** Another account on the same Mac connects to a supervisor's control socket, then runs commands in the guest or stops it.

**Controls.** The workload's folder is private to the user, and each connection has to start with the workload's key (C7).

## R6: Mac exhausted by workloads

**Attack.** A program in a guest runs all its processors and fills its memory and disks. Or the user forgets workloads, and each one goes on running.

**Controls.** Each virtual machine has a fixed size (C11). It gets 4 processors and 6 GiB of memory, and its two writable disks have 2 GiB each.

**Residual.** afakt doesn't limit the number of workloads or how long they run. A workload runs until the user deletes it or the Mac shuts down. No command lists the workloads that are running. The image cache grows with each new image, because afakt doesn't delete old ones.

A hostile image can also make the supervisor's memory grow while it boots. The supervisor collects a list of open ports until the guest stops adding to it, and the list has no size limit. `afakt` stops the boot after 90 seconds.

## R7: Stop delayed by a guest

**Attack.** A guest keeps its connection open and doesn't answer health checks. The user runs `delete`.

**Controls.** A stop doesn't depend on the guest, because the supervisor stops the virtual machine itself. `afakt` ends a supervisor that doesn't answer, and the virtual machine ends with it (C9).

**Residual.** Before it stops a workload, `delete` waits up to 90 seconds for the guest to pass a health check. It then stops the guest and reports an error, although the workload is gone.

`shell` sends each key to the guest, including the interrupt key. If the guest stops answering, the user has to close the terminal or delete the workload from another one, because `shell` doesn't have a key of its own that ends the session.

## Not registered

- **Root inside the guest.** No guarantee rests on anything inside the guest. Root there matters as a step toward R1 or R2.
- **Other processes of the user's account.** They can read a workload's key and stop its supervisor. A workload doesn't add to what they can do, because they already have the user's rights.
- **Data sent out of a guest.** The guest has no network. Data gets out through the output that the user sees, or through R1 or R2.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
