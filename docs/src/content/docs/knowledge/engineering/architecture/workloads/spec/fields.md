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

The first table has the fields of the workload, and the second one those of each container in it. [Rules and limits](rules.md) apply to both.

## Fields of the workload

| Field | Meaning | Without it |
| --- | --- | --- |
| `type` | The purpose of the workload. See [Types](../model.md#types) | Required |
| `resources` | `vcpus`, `memory`, and `disks`. See [Resources](resources.md) | The template decides, and then the server's configuration |
| `worker_selector` | Labels that the worker must have, such as `os` and `architecture`. See [Needs of a workload](../scheduling.md#needs-of-a-workload) | Any worker fits |
| `priority` | `low`, `normal`, or `urgent`. The place on the waiting list | `normal` |
| `lease` | `ttl` and `idle_timeout`. See [Lease](../lifecycle.md#lease) | The server's defaults |
| `workspace` | `repository` as `OWNER/NAME`, and `ref`, a branch, tag, or commit. See [Workspace contents](../../workspaces/contents.md#sources) | A [workspace without a repository](../../workspaces/contents.md#a-workspace-without-a-repository), which starts empty. Without `ref`, the default branch |
| `llm_profile` | The model account that its requests go through. See [Network credentials](../network-credentials.md) | No access to models |
| `security` | The confinement of every container. See [Security presets](../security-presets.md) | The type decides |
| `addons` | Names of [add-ons](../add-ons.md), up to 16 | None |
| `restart_policy` | `never`, `on-failure`, or `always` | The type decides |
| `termination_grace` | Time between `TERM` and `KILL` at a stop, up to 60 seconds (proposed) | `10s` |
| `active_deadline` | The longest time that the workload may run, counted from the [worker's claim](../scheduling.md#from-the-reservation-to-the-start) of the start | Only the lease ends it |
| `default_container` | The container that `exec`, `shell`, and `logs` use when nobody names one | The first main container |
| `volumes` | Named storage, up to 128 entries | None |
| `run_files` | References to stored files for `/input` and `/context`, with their paths. See [Volumes](volumes.md) | Both folders are empty |
| `files` | Files at other paths, which only a launcher in the server can set. See [Files of a launcher](volumes.md#files-of-a-launcher) | None |
| `init_containers`, `containers` | Up to 128 entries each | See [Types](../model.md#types) |

## Fields of a container

| Field | Meaning |
| --- | --- |
| `name` | Unique among all containers of the workload. Lowercase letters, digits, and hyphens, up to 63 characters. Commands, routes, logs, and cgroups use this name |
| `image` | An image reference. Without it, the default of the [type](../model.md#types) |
| `command`, `args` | Replace the `Entrypoint` and the `Cmd` of the image. They don't go through a shell |
| `hold` | Keep the container open without a command, for `exec` and `shell` |
| `env`, `working_dir` | Variables as `NAME=value`, which replace the image's variables of the same name, and the folder to start in |
| `tty`, `stdin` | Give the main process a terminal, or keep its input open for `attach` |
| `input` | A reference to [stored content](../launchers.md#content-stays-out-of-workflows) that the main process gets as its whole input. It excludes `stdin` |
| `user` | Who runs the main process: `image` (the image's own user), `run` (1000:1000), or `root`. See [User of the main process](../model.md#user-of-the-main-process) |
| `mounts` | Entries with `volume`, `path`, and `read_only` |
| `ports` | Ports for the Transmission Control Protocol (TCP) that the container listens on. This publishes nothing, and there's no port on the host |
| `restart_policy` | Replaces the policy of the workload. On an init container, `always` makes a sidecar |
| `startup_probe`, `readiness_probe` | See [Probes](../model.md#probes) |
| `resources` | `vcpus` and `memory` limits inside the virtual machine |
| `security` | Replaces the workload's setting for this container. afakt doesn't merge the two |
| `addons` | The add-ons that this container may use. If no container lists an add-on, only the default container can use it. Once any container lists an add-on, access narrows to the containers that list it (proposed). See [Add-ons](../add-ons.md#grants) |
