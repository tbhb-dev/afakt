---
type: Architecture
title: Security presets
description: Named sets of security settings for containers. Covers each setting in strict, standard, and privileged, how a spec changes single ones, and who may use which preset.
x-afakt-id: 01mag7azt3e90bgh5d67g8r4dk
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:32:22Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:32:22Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Security presets

Whoever writes a workload's spec shouldn't have to know every security setting of Linux. A spec picks a **security preset** instead. It sets them all at once. From the tightest to the loosest, the presets are `strict`, `standard`, and `privileged`.

| Preset | In short | Default for |
| --- | --- | --- |
| `strict` | The root filesystem is read-only. Tasks run without root and under Landlock | Workloads of the type `agent` |
| `standard` | About what `docker run` gives. Most images work without changes | All other types |
| `privileged` | Root in the virtual machine, with nothing held back | Nothing. Someone has to ask for it |

**The security boundary is the [virtual machine](containment.md),** whatever the preset. A looser preset lets a container do more to its own guest, and to nobody else's. The [network policies](network-policies.md) apply on the host, and the preset has no effect on them.

[Workload model](model.md) defines the other terms, and [Container hardening](container-hardening.md) explains the settings. Having named presets is a decision. Which presets, with which settings and defaults, is still a proposal.

## Settings

### Of the container

containerd applies these when it creates the container. They can't change later.

| Setting | `strict` | `standard` | `privileged` |
| --- | --- | --- | --- |
| Root filesystem | Read-only | Writable | Writable |
| Capabilities of `afakt-container-init` | The default 14 | The default 14 | All |
| Most capabilities that a main process can get | None | The default 14 | All |
| `no_new_privs` for the container | On | Off | Off |
| System call filter | On | On | None |
| Paths in `/proc` and `/sys` | Some hidden, some read-only | Some hidden, some read-only | All visible. `/proc/sys` and `/sys` are writable |
| Devices | The basic ones, such as `/dev/null` | The basic ones | All devices of the guest, including its disks |

These are the same in all presets:

- **Namespaces.** Mounts, process IDs, and cgroups are the container's own. It shares the network, the hostname, and shared memory between processes.
- **Mount options.** Writable mounts have `nosuid` and `nodev`. [Container filesystem](container-filesystem.md) has the list.
- **`/sys/fs/cgroup`.** Root in the container can write there, because `afakt-container-init` needs that.

`standard` turns `no_new_privs` off on purpose. containerd turns it on by default, but Docker doesn't, and images with `sudo` depend on that.

### Of each task

`afakt-container-init` applies these when it starts a task:

| Task | Setting | `strict` | `standard` | `privileged` |
| --- | --- | --- | --- | --- |
| Main process | User | The run user | The image's user | The image's user |
| | Capabilities, if it's root | None | The default 14 | All |
| | Landlock | Narrow rules | None | None |
| | `no_new_privs` | On | Off | Off |
| Command from `exec` or `shell` | User | The run user | The run user | The run user |
| | Capabilities | None | None | None |
| | Landlock | Narrow rules | Wide rules | Wide rules, plus `/proc` and `/sys` |
| | `no_new_privs` | On | On | On |
| Launch | User | From the agent's profile | From the agent's profile | From the agent's profile |
| | Capabilities, even as root (proposed) | None | None | None |
| | Landlock | Narrow rules | Narrow rules | Narrow rules |
| | `no_new_privs` | On | On | On |

- **A launch is the same in every preset.** Its limits come from the agent's profile. In a `standard` container, the root filesystem is writable, and Landlock still stops the launch from writing there.
- **A command never runs as root,** in any preset. For a root shell, use [`afakt workload debug`](command-execution.md).
- **Port lists don't depend on the preset.** Commands have the default list, and launches the one from their profile.

## Which one to use

| You want to | Preset |
| --- | --- |
| Run an agent | `strict`, the default |
| Run an image from a registry, like the one of a database | `standard`, the default |
| Use `sudo` or a root process in a main process | `standard` |
| Give an agent Docker | `strict` for the settings, with the Docker add-on. For permissions, it counts as `privileged` |
| Mount file systems, load kernel programs, or open the guest's devices | `privileged` |

How common problems with an unchanged image show up:

| Problem | `strict` | `standard` and `privileged` |
| --- | --- | --- |
| A tool writes outside the work folders, `/go` for one | Fails. A scratch volume at that path helps, and starts with the image's files | Works in a main process. In a command, it works if the run user may write there |
| `sudo` | Fails | Works in a main process. Fails in a command |
| `apt-get install` as root | Fails | Works in a main process |
| The image's `PATH`, groups, and home folder | Kept | Kept |

## In the spec

```json
{
  "security": {"preset": "standard"},
  "containers": [
    {"name": "main", "image": "ubuntu:26.04"},
    {"name": "web", "image": "nginx:1.29",
     "security": {"preset": "strict", "read_only_root": false}}
  ]
}
```

On the command line, `--security PRESET` sets the preset of the workload. Fields can change single settings:

| Field | Values | Tightest preset that allows it |
| --- | --- | --- |
| `preset` | `strict`, `standard`, `privileged` | The preset itself |
| `read_only_root` | `true` | `strict` |
| | `false` | `standard` |
| `no_new_privileges` | `true` | `strict` |
| | `false` | `standard` |
| `capabilities` | `drop`: a list to remove | `strict` |
| | `add`: some of the default 14 | `standard` |
| | `add`: any other | `privileged` |
| `seccomp` | `default` | `strict` |
| | `unconfined` | `privileged` |
| `unmask` | `false` | `strict` |
| | `true` | `privileged` |
| `write_paths` | More folders that commands and launches can write. Not in `/.afakt`, `/proc`, or `/sys` | `standard` |

The `user` of a container counts too. Root needs `standard`. If the image has a user name instead of a number, afakt counts it as root until the worker has read the image's `/etc/passwd`.

**No field takes a profile of your own** for system calls or for AppArmor. If the default filter is too tight, the only other choice is `unconfined`, and that's visible to a policy.

### Order

The server works out the settings of each container when it accepts the spec:

1. It starts with the workload's preset, or with the default for the type.
2. If the container has a `security` field, that field replaces the workload's. afakt doesn't merge them.
3. Single fields change the result.
4. [Add-ons](add-ons.md) give the container what they need.
5. From the result, the server works out the **effective level**: the tightest preset that allows every setting.

In the preceding example, `web` starts from `strict` and has a writable root filesystem. Its effective level is `standard`.

A template can set the same fields. The command line and the request come after it and replace its values.

**The name of the preset never goes to the guest.** The host sends the settings. [Container init](container-init.md) describes that call.

## Who may use which

**afakt checks the effective level, and not the name of the preset.** With every capability added, a `standard` container counts as `privileged`. The check happens before the server picks a machine, and an error says which setting was the reason: `security-not-allowed`.

| Who asks | Limit |
| --- | --- |
| A person or a service, through the API | The server's policies. They see the highest effective level in the spec, and the add-ons |
| An agent's launch | The `security` field in the agent's profile. It has a `default` and a `max`, and both are `strict` unless the profile says something else |
| A person with `--local` | None. The virtual machine is a process of their own. The event log of the workload records the level |
| A program in a guest | It can't ask. Guests have no access to this API |

- **The first releases have no policies in the API.** Until then, whoever can create a workload can create a `privileged` one. The virtual machine and the network rules apply all the same.
- **Nothing can raise the level of a running workload.** `afakt workload update` has no `security` field.
- **The `max` of an agent belongs to the agent.** Later changes can only lower it.
- **A launch as root needs a `max` of `standard`,** or higher.

### Docker

A container with the [Docker add-on](add-ons.md) has the effective level `privileged`, whatever its settings say. Whoever controls Docker's socket is root in the guest.

The settings of the container don't change, though. Docker works from a `strict` container, so there's no reason to turn off its other limits. The other containers of the workload keep their level too.

**Allowing Docker also allows root.** The levels are in order, and a profile with `max: privileged` permits everything under it. A profile can't allow Docker and forbid root. In the guest, both lead to the same power.

## afakt's own containers

Some containers come from afakt. They start from `strict`, and no spec can change them. Each exception has a reason:

| Container | Exception | Reason |
| --- | --- | --- |
| Editor | The home folder and the workspace are writable mounts | It saves settings and edits files |
| Debug | Root, with the default 14 capabilities and `SYS_PTRACE`. It sees the processes of the other container, and has no Landlock | Its purpose is to look into another container |
| Debug | A writable root filesystem, which goes away with the container | People install tools there |
| Setup in a [builder](model.md) workload | A writable root filesystem | Setup scripts install packages |

A debug container doesn't get more than that, even if the container that it looks into is `privileged`.

## What afakt records

- **The spec as someone wrote it.**
- **The settings of each container after all steps,** with its add-ons, its effective level, and the version of its preset. `afakt workload view` shows them. The audit record of the create has the level.

**Each change of a setting in a preset raises its version.** After a [park](lifecycle.md), a workload comes back with the settings that it had, so an update of afakt doesn't change it halfway. The server checks its permissions again, and a tighter policy can refuse it. New workloads get the newest version.

## When something is wrong

| Situation | Result |
| --- | --- |
| The effective level is above what the caller or the profile allows | The server refuses the spec or the launch: `security-not-allowed`, with the setting |
| An add-on needs a higher level than the caller may use | The same error, with the name of the add-on |
| `write_paths` has a folder in `/.afakt`, `/proc`, or `/sys` | The server refuses the spec |
| A setting works on the host's side but not in the guest | The create fails. The workload doesn't start with weaker settings |

## In the first iteration

Presets don't exist yet, and a spec can't change these settings:

| Setting | Now |
| --- | --- |
| Root filesystem | Writable. Processes run as user 1000, so most of it isn't writable for them |
| User | 1000. That applies to commands too |
| Capabilities | The default 14 for the container. Its processes have none |
| `no_new_privs` | On |
| System call filter, Landlock | None |
| Docker | A yes-or-no field on a launch, and no check of the level |

## Open questions

- **Are these the right presets and defaults?** The recommendation is to take them as proposed, with `strict` for agents and `standard` for the rest. `strict` for everything would break most images on first use, and wouldn't change the security boundary.
- **Should commands in `standard` and `privileged` run outside Landlock?** The recommendation is yes, for workloads without an agent launch, because `sudo` can't work otherwise. [Container hardening](container-hardening.md) has more on that.
