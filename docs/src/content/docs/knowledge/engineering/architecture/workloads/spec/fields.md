---
type: Architecture
title: Fields of the workload spec
description: Each field of a workload and of a container in the workload spec, with its meaning.
x-afakt-id: 01mb13ta9vf1vtt77x03cmdys4
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T14:38:37Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Fields, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Fields of the workload spec

The first table has the fields of the workload, and the second one those of each container in it. [Rules and limits](rules.md) apply to both. The [schemas of the lasting workload](../../../../rfcs/archived/0008-workload-objects/schemas.md) have every field with its values. They stay with the RFC until a build moves them into `api/`.

## Fields of the workload

| Field | Meaning | Without it |
| --- | --- | --- |
| `resources` | `vcpus`, `memory`, and `disks`. See [Resources](resources.md) | The server's configuration decides |
| `workerSelector` | Labels that the worker must have, such as `os` and `architecture`. See [Needs of a workload](../scheduling.md#needs-of-a-workload) | Any worker fits |
| `priority` | `Low`, `Normal`, or `Urgent`. The place on the waiting list | `Normal` |
| `lease` | `ttl` and `idleTimeout`. See [Lease](../lifecycle.md#lease) | The server's defaults |
| `workspace` | `git` or `folder`, the [source](../../workspaces/volume.md#sources) of the project's files | An empty folder |
| `fromSnapshot` | The snapshot that the disks [start from](../snapshots.md#starting-from-one) | Disks don't start from a snapshot |
| `input` | Parameters and outputs of other workloads, as [input](../input-output.md#input) | No input |
| `output` | A folder for [output](../input-output.md#output) | No output |
| `llmProfile` | The model account that its requests go through, as `PROVIDER:NAME`. Refused for a task or conversation. See [Network credentials](../network-credentials.md) | No access to models |
| `credentials` | [Credentials](../../../../rfcs/0009-credential-brokering/index.md) that afakt adds to matching requests | None |
| `proxy` | `limits` of the [workload proxy](../supervision.md), such as `memory` and `egress`. See [Limits of a workload](../../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload). Comes in a [later step](../../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps) | The server's configuration, `workloads.limits.proxy` |
| `logs` | `limits` of the stored output of a container and of the console. The same page has them, and they come in the same step | The server's configuration, `workloads.limits.logs` |
| `security` | The confinement of every container. See [Security presets](../security-presets.md) | `Standard`, or what [the template](../instances.md#the-template) says for a task or conversation |
| `addons` | Names of [add-ons](../add-ons.md), up to 16 | None |
| `restartPolicy` | `Never`, `OnFailure`, or `Always` | `Never` |
| `terminationGrace` | Time between `TERM` and `KILL` at a stop, up to 60 seconds (proposed) | `10s` |
| `activeDeadline` | The longest time that an instance may run, counted from the [worker's claim](../scheduling.md#from-the-reservation-to-the-start). Time spent suspended doesn't count | Only the lease ends it |
| `retention` | How long afakt [keeps the disks](../storage.md#deletion-by-age), or `forever` | The server's setting |
| `defaultContainer` | The container that `exec`, `shell`, and `logs` use when nobody names one | The first main container |
| `volumes` | Named storage, up to 128 entries | None |
| `files` | Files at other paths, which only a launcher in the server can set. See [Files of a launcher](volumes.md#files-of-a-launcher) | None |
| `initContainers`, `containers` | Up to 128 entries each | One container, `main`, as [the template](../instances.md#the-template) has it |

## Fields of a container

| Field | Meaning |
| --- | --- |
| `name` | Unique among all containers of the workload. Lowercase letters, digits, and hyphens, up to 63 characters. Commands, routes, logs, and cgroups use this name |
| `image` | An image reference. Without it, the [default image](../instances.md#the-template) |
| `command`, `args` | Replace the `Entrypoint` and the `Cmd` of the image. They don't go through a shell |
| `hold` | Keep the container open without a command, for `exec` and `shell` |
| `env`, `workingDir` | Variables as `NAME=value`, which replace the image's variables of the same name, and the folder to start in |
| `tty`, `stdin` | Give the main process a terminal, or keep its input open for `attach` |
| `stdinContent` | A reference to [stored content](../launchers.md#content-stays-out-of-workflows) that the main process gets as its whole standard input. It excludes `stdin` |
| `user` | Who runs the main process: `Image` (the image's own user), `Run` (1000:1000), or `Root`. See [User of the main process](../model.md#user-of-the-main-process) |
| `mounts` | Entries with `volume`, `path`, and `readOnly` |
| `ports` | Ports for the Transmission Control Protocol (TCP) that the container listens on. This publishes nothing, and there's no port on the host |
| `restartPolicy` | Replaces the policy of the workload. On an init container, `Always` makes a sidecar |
| `startupProbe`, `readinessProbe` | See [Probes](../model.md#probes) |
| `resources` | `vcpus` and `memory` limits inside the virtual machine |
| `security` | Replaces the workload's setting for this container. afakt doesn't merge the two |
| `addons` | The add-ons that this container may use. If no container lists an add-on, only the default container can use it. Once any container lists an add-on, access narrows to the containers that list it (proposed). See [Add-ons](../add-ons.md#grants) |
