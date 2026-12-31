---
type: Architecture
title: Security presets
description: Named sets of security settings for containers. Covers each setting in strict, standard, and privileged, how a spec changes single ones, who may use which preset, and development containers.
x-afakt-id: 01mag7azt3e90bgh5d67g8r4dk
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:57:50Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T05:15:47Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 16}
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../constraints/docker-socket-is-root.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Security presets

Whoever writes a workload's spec shouldn't have to know every security setting of Linux. A spec picks a **security preset** instead. It sets them all at once. From the tightest to the loosest, the presets are `Strict`, `Standard`, and `Privileged`.

| Preset | In short | Default for |
| --- | --- | --- |
| `Strict` | The root filesystem is read-only. Tasks run without root and under Landlock | Tasks and conversations whose agent profile has no `default` |
| `Standard` | About what `docker run` gives. Most images work without changes | One-off workloads |
| `Privileged` | Root in the virtual machine, without limits | Nothing. Someone has to ask for it |

**The security boundary is the [virtual machine](containment.md),** whatever the preset. A looser preset lets a container do more to its own guest, and to nobody else's. The [network policies](network-policies.md) apply on the host, and the preset has no effect on them.

[Workload model](model.md) defines the other terms, and [Container hardening](container-hardening.md) explains the settings. Having named presets is a decision. Which presets, with which settings and defaults, is still a proposal.

## Settings

### Of the container

containerd applies these when it creates the container. They can't change while it runs.

| Setting | `Strict` | `Standard` | `Privileged` |
| --- | --- | --- | --- |
| Root filesystem | Read-only | Writable | Writable |
| System call filter | On | On | None |
| Paths in `/proc` and `/sys` | [Some masked, some read-only](container-hardening.md#masked-paths) | Some masked, some read-only | All visible. `/proc/sys` and `/sys` are writable |
| Devices | The basic ones, such as `/dev/null` | The basic ones | All devices of the guest, including its disks |

These are the same in all presets:

- **Namespaces.** Mounts, process IDs, and cgroups are the container's own. It shares the network, the hostname, and shared memory between processes.
- **Mount options.** Writable mounts have `nosuid` and `nodev`, and programs can run from them. [Container filesystem](container-filesystem.md) has the list, and the size of `/dev/shm`.
- **`/sys/fs/cgroup`** is read-only, also for root. In `Privileged`, root can mount another copy that isn't.
- **`catatonit`,** process 1 of a container without a command, runs as the run user. It has no capabilities, and `no_new_privs` is on (proposed).

### Of each task

A task gets these when it starts. `runc` sets the user, the capabilities, and `no_new_privs`, and [afakt's launcher](container-init.md#the-launcher) applies Landlock:

| Task | Setting | `Strict` | `Standard` | `Privileged` |
| --- | --- | --- | --- | --- |
| Main process | User | The run user | The image's user | The image's user |
| | Capabilities, if it's root | None | The default 14 | All |
| | Landlock | Narrow rules | None | None |
| | `no_new_privs` | On | Off | Off |
| Command from `exec` or `shell` | User | The run user | The run user | The run user |
| | Capabilities | None | None | None |
| | Landlock | Narrow rules | Wide rules | Wide rules, plus `/proc` and `/sys` |
| | `no_new_privs` | On | On | On |
| [Hook](#development-containers) (proposed) | User | The run user | The image's user for tools | The image's user for tools |
| | Capabilities, if it's root | None | The default 14 | All |
| | Landlock | Narrow rules | None | None |
| | `no_new_privs` | On | Off | Off |
| Launch, as the main process | User | The run user, or root if somebody asks for it at that launch and the agent's profile allows it | The same | The same |
| | Capabilities, even as root (proposed) | None | None | None |
| | Landlock | Narrow rules | Narrow rules | Narrow rules |
| | `no_new_privs` | On | On | On |

- **`PATH`, groups, and home folder come from the image** in every preset. The groups can't give a task more than the image already does.
- **[Add-ons](add-ons.md#grants) come on top.** In a container with Docker, every task gets the socket, its group, and Landlock's rule for it, commands included.
- **`no_new_privs` is off in `Standard`** for a main process, on purpose. containerd turns it on by default, but Docker doesn't, and images with `sudo` depend on that.
- **A launch is the same in every preset.** Its limits come from the agent's profile, and root is a choice for one launch. In a `Standard` container, the root filesystem is writable, and Landlock still stops the launch from writing there. But the container itself has fewer limits, and so have its neighbors, such as a main process without `no_new_privs` in a sidecar. For that reason, the highest level in its profile has to cover the container.
- **A command never runs as root,** in any preset. For a root shell, use [`afakt workload debug`](command-execution.md).
- **Port lists don't depend on the preset.** Commands and launches have the [same list](container-hardening.md#ports).

## Which one to use

| You want to | Preset |
| --- | --- |
| Run an agent | `Strict`, the default without one in the profile |
| Run an image from a registry, like the one of a database | `Standard`, the default for a one-off workload |
| Use `sudo` or a root process in a main process | `Standard` |
| Give an agent Docker | `Strict` for the settings, with the Docker add-on. For permissions, it counts as `Privileged` |
| Mount file systems, load kernel programs, or open the guest's devices | `Privileged` |

How common problems with an unchanged image show up:

| Problem | `Strict` | `Standard` and `Privileged` |
| --- | --- | --- |
| A tool writes outside the work folders, `/go` for one | Fails. A scratch volume at that path helps, and starts with the image's files | Works in a main process. In a command, it works if the run user may write there |
| `sudo` | Fails | Works in a main process. Fails in a command |
| `apt-get install` as root | Fails | Works in a main process |
| The image's `PATH`, groups, and home folder | Kept. A new home disk [starts with the image's files](../workspaces/contents.md#first-contents-of-the-home-folder) | The same |

## Development containers

A [development container](https://containers.dev/) is an image with the tools of a project, described in a `devcontainer.json`. **Its image runs in `Standard` without changes.** Only `sudo` in a command doesn't work, as the preceding table says.

**Reading `devcontainer.json` is optional** (proposed). Without `--devcontainer[=PATH]`, `afakt` says that it found the file, and doesn't use it. With the option:

1. A [builder](model.md) workload with Docker builds the image and its Features, with the [reference tool](https://github.com/devcontainers/cli).
2. A list of known fields turns into fields of the spec: the user, environment, hooks, ports, and resources. A Feature for Docker turns into `addons: [docker]`.
3. afakt refuses every other field, and the message names it. Files for Compose are among them, until workloads can have more than one container.

**Hooks** are the commands of such a file, such as `onCreateCommand`, `postCreateCommand`, and `postStartCommand`. Each one is a task, which runs through `exec` in a container that `catatonit` holds open. A hook is the repository's code and not a person's command, so it has the limits of a main process. In `Standard`, a hook can use `sudo`. In `Strict`, a hook that needs more fails, and the create reports it. Workloads of tasks and conversations don't run hooks.

**An image never raises its own level.** Development containers can ask for rights in a label of the image, such as `SYS_PTRACE` or no system call filter. Every layer could add one. afakt reads the label only to say what it ignored.

## In the spec

```json
{
  "security": {"preset": "Standard"},
  "containers": [
    {"name": "main", "image": "ubuntu:26.04"},
    {"name": "web", "image": "nginx:1.29",
     "security": {"preset": "Strict", "readOnlyRoot": false}}
  ]
}
```

On the command line, `--security PRESET` sets the preset of the workload. Fields can change single settings:

| Field | Values | Tightest preset that allows it |
| --- | --- | --- |
| `preset` | `Strict`, `Standard`, `Privileged` | The preset itself |
| `readOnlyRoot` | `true` | `Strict` |
| | `false` | `Standard` |
| `noNewPrivileges` | `true` | `Strict` |
| | `false` | `Standard` |
| `capabilities` | `drop`: a list to remove | `Strict` |
| | `add`: some of the default 14 | `Standard` |
| | `add`: any other | `Privileged` |
| `seccomp` | `Default` | `Strict` |
| | `Unconfined` | `Privileged` |
| `unmask` | `false` | `Strict` |
| | `true` | `Privileged` |
| `writePaths` | More folders that commands and launches can write, up to 64. Not `/`, and nothing in `/.afakt`, `/proc`, or `/sys` | `Standard` |

The `user` of a container counts too. Root needs `Standard`. If the image has a user name instead of a number, afakt counts it as root until the worker has read the image's `/etc/passwd`.

**No field takes a profile of your own** for system calls or for AppArmor. If the default filter is too tight, the only other choice is `Unconfined`, and that's visible to a policy.

### Order

The server works out the settings of each container when it accepts the spec:

1. It starts with the workload's preset. Without one, that's [the workload's default](instances.md#the-template).
2. If the container has a `security` field, that field replaces the workload's. afakt doesn't merge them.
3. Single fields change the result.
4. [Add-ons](add-ons.md) give the container what they need.
5. From the result, the server works out the **effective level**: the tightest preset that allows every setting.

In the preceding example, `web` starts from `Strict` and has a writable root filesystem. Its effective level is `Standard`.

**The name of the preset never goes to the guest.** The host sends the settings. [Container processes](container-init.md#a-containers-life) describes that call.

## Who may use which

**afakt checks the effective level, and not the name of the preset.** With every capability added, a `Standard` container counts as `Privileged`. The check happens before the server picks a machine, and an error says which setting was the reason: `security-not-allowed`.

| Who asks | Limit |
| --- | --- |
| A person or a service, through the API | The server's policies for `workloads.create`. They see `addons` and `securityLevel` (the highest effective level in the spec) |
| Whoever starts a launch of an agent | The `security` field in the agent's profile. It has a `default` and a `max`, and both are `Strict` unless the profile says something else |
| A program in a guest | It can't ask. Guests have no access to this API |

- **The first releases have no policies in the API.** Until then, whoever can create a workload can create a `Privileged` one. The virtual machine and the network rules apply all the same.
- **Nothing can raise the level of a running instance.** A change of `security` [takes a new instance](instances.md#effect-of-a-change).
- **The `max` belongs to the agent.** A task's `max` can't rise. An authorized, recorded [change of a conversation's profile](../agents/tasks-and-conversations.md#changes-of-a-conversations-profile) can raise its `max`, up to what the caller may grant. The higher level waits for the running turn to end, and starts with the next instance.
- **Whoever starts a launch may choose its level** (proposed), up to the `max` of its agent's profile. Without a choice, it gets the `default`.
- **A launch as root needs a `max` of `Standard` or higher** in its agent's profile, and a task or message has to [ask for it](../agents/tasks-and-conversations.md#root). No profile makes root the default.

### Other rules for a workload

| | Question | Who applies it |
| --- | --- | --- |
| Agent profile | What may this agent run with? | The server, at the launch |
| [Network policy](network-policies.md) | What may this workload reach? | The host |
| Security preset | What may this container do in its virtual machine? | The guest: containerd, the kernel, and afakt's launcher |

The network doesn't follow the preset. `Privileged` doesn't open a destination, and `Strict` doesn't close one. A `Privileged` container can get around the capture in the guest, and it still only reaches what the host allows.

### Docker

A container with the [Docker add-on](add-ons.md) has the effective level `Privileged`, whatever its settings say. Whoever controls Docker's socket is root in the guest.

The settings of the container don't change, though. Docker works from a `Strict` container, so there's no reason to turn off its other limits. An agent that needs Docker runs with the settings of `Strict`, and its profile says `max: Privileged`. The other containers of the workload keep their level too.

**Allowing Docker also allows root.** The levels are in order, and a profile with `max: Privileged` permits everything under it. A profile can't allow Docker and forbid root. In the guest, both lead to the same power.

## afakt's own containers

Some containers come from afakt. **They're as hardened as their job allows,** which is a decision. They start from `Strict`, and no spec can change them. Each exception has a reason (proposed):

| Container | Exception | Reason |
| --- | --- | --- |
| [Editor](network-ingress.md#container-of-the-editor) | A home folder and the workspace are writable mounts | It saves settings and edits files |
| Editor | No Landlock for the editor itself. Its terminals are commands, and have it | Extensions and language servers need more paths |
| Debug | Root, with the default 14 capabilities and `SYS_PTRACE`. It sees the processes of the other container, and has no Landlock | Its purpose is to look into another container |
| Debug | A writable root filesystem, which goes away with the container | People install tools there |
| Setup in a [builder](model.md) workload | A writable root filesystem | Setup scripts install packages. The container lasts for one build |

A debug container doesn't get more than that, even if the container that it looks into is `Privileged`.

## What afakt records

- **The spec as someone wrote it.**
- **The settings of each container after all steps,** in `status` of the instance. That's every setting, with `addons`, `effectiveLevel`, `preset`, and `presetVersion`. `afakt workload view` shows them. The audit record of the create has the level.

**Each change of a setting in a preset raises its version,** and the release notes list it. An instance keeps its settings also while it's [suspended](instances.md#idle-conversations), so an update of afakt doesn't change it halfway. Only a new instance gets the newest version. The server checks its permissions again, and a tighter policy can refuse it.

## When something is wrong

| Situation | Result |
| --- | --- |
| The effective level is above what the caller or the profile allows | The server refuses the workload, the agent, or the launch: `security-not-allowed`, with the setting |
| An add-on needs a higher level than the caller may use | The same error, with the name of the add-on |
| `writePaths` has a folder in `/.afakt`, `/proc`, or `/sys` | The server refuses the spec |
| `devcontainer.json` has a field that afakt doesn't know | The create fails, with the name of the field (proposed) |
| A setting works on the host's side but not in the guest | The create fails. The workload doesn't start with weaker settings |

## Compared with Kubernetes and Docker

Kubernetes has three [Pod Security Standards](https://kubernetes.io/docs/concepts/security/pod-security-standards/). From loose to tight, they have the names Privileged, Baseline, and Restricted. They only check a pod's settings. A preset of afakt also fills them in.

| Preset | Close to | Differences |
| --- | --- | --- |
| `Strict` | Restricted | Adds a read-only root and Landlock. A launch as root has no capabilities, but its user is root, which Restricted doesn't allow |
| `Standard` | `docker run` without options | Commands run as the run user and under Landlock. Baseline is one capability tighter, because it doesn't allow `NET_RAW` |
| `Privileged` | `docker run --privileged` | Ends at the virtual machine |

## Tests that have to pass

These run on images that nobody prepared: development containers, `postgres`, `nginx`, and one without a shell.

- **Each setting does what the tables say,** in `Strict` and in `Standard`.
- **An image that works with `docker run` works in `Standard`.** The exceptions are the network, and a user who doesn't own `/workspace`. If another one turns up, this design is wrong.
- **`sudo`** works in a main process in `Standard`, and fails in a command.
- **A task without capabilities** has an empty bounding set.
- **`Strict` starts from an image** that lacks the folders for afakt's mounts.
- **The wide rules** keep `/.afakt` closed. The test also measures how long they take.

## In the first iteration

Presets don't exist yet, and a spec can't change these settings:

- **The root filesystem is writable.** Everything runs as user 1000, commands too, so most of it isn't writable for them.
- **The container has the default 14 capabilities,** and its processes have none.
- **`no_new_privs` is on.** There's no system call filter and no Landlock.
- **There's no setting for Docker.**

## Open questions

- **Are these the right presets and defaults?** The recommendation is to take them as proposed, with `Strict` for agents and `Standard` for the rest. `Strict` for everything would break most images on first use, and wouldn't change the security boundary.
- **Should commands in `Standard` and `Privileged` run outside Landlock?** The recommendation is yes, for workloads without an agent launch, because `sudo` can't work otherwise. [Container hardening](container-hardening.md) has more on that.
- **How far does the support for development containers go?** The recommendation is what [Development containers](#development-containers) proposes, with Compose later. Without any support, projects would have to write a Dockerfile.
