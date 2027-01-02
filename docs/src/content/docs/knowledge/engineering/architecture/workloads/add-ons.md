---
type: Architecture
title: Add-ons
description: Named extras for the virtual machine of a workload, such as Docker, that a container can't bring itself. Covers the manifest, disks, services, start order, grants, and who may publish and use one.
x-afakt-id: 01mag7azs5eqs8qjmr431dcc4t
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:57:50Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T05:15:47Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 6}
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/server/no-worker-fits.yaml
    - ../../../../../../constraints/docker-socket-is-root.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Add-ons

Most software for a workload belongs in a container image, but some of it doesn't work there. The Docker daemon needs root in the virtual machine, and also kernel modules. An **add-on** packages software like that. It has a name, and a workload lists that name in its spec.

```yaml
addons: [docker]
```

On the command line, that's `--addon docker`, for `create`, `run`, and a new task or conversation.

Without add-ons, there would be a special switch for Docker, and another one for the next case. With them, one mechanism covers the disk, the services, the rights, and the check that it all works.

[Workload model](model.md) defines the other terms.

## Is it an add-on?

Yes, if it needs at least one of these:

- a process in the virtual machine, outside all containers,
- a kernel module, a kernel setting for the whole machine, or a device,
- a right that a container's spec can't express.

| Candidate | Add-on? | Reason |
| --- | --- | --- |
| Docker | Yes, the first one | A root service, kernel modules, and a socket |
| `linux-sandbox`, the sandbox of [Bazel](https://bazel.build/docs/sandboxing) | Yes, as `bazel-sandbox` | It mounts a new `/proc` and makes namespaces, which the system call filter of a container refuses. It's only a grant, without a disk |
| Drivers for GPUs | Later | A device and kernel modules. Nobody has tested yet whether the hypervisors can pass a GPU through |
| A browser for tests | No | Chrome, Playwright, and Puppeteer ran in an ordinary container in tests, with `--no-sandbox` |
| A database | No | It's a sidecar |
| A compiler | No | It belongs in an image, or in an `image` volume |

## Manifest

Each add-on has a manifest, a JSON file in the afakt repository beside the build of its disk (proposed). The one for Docker:

```json
{
  "schema": "afakt.addon/v1",
  "name": "docker",
  "description": "Docker Engine, buildx and Compose, run by the guest.",
  "level": "Privileged",
  "disk": {"mount": "base-overlay"},
  "requires": [],
  "conflicts": [],
  "kernel": {
    "modules": ["bridge", "nf_nat", "nft_compat", "xt_MASQUERADE", "xt_addrtype", "xt_conntrack"],
    "sysctls": {}
  },
  "services": [
    {"name": "dockerd", "type": "longrun", "after": ["containerd"],
     "ready": {"http_unix": "/run/docker.sock", "path": "/_ping", "timeout": "30s"}}
  ],
  "state": [
    {"path": "/var/lib/docker", "backing": "scratch", "owner": "0:0", "mode": "0710"}
  ],
  "grants": [
    {"type": "socket", "source": "/run/docker.sock", "path": "/var/run/docker.sock",
     "group": "run", "mode": "0660"}
  ],
  "egress": {
    "at_start": [],
    "in_use": ["registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com"]
  }
}
```

The list of modules is shorter here than in the real file, and the destinations are examples.

| Field | Meaning |
| --- | --- |
| `schema` | The version of the format. A build refuses one that it doesn't know |
| `name` | Lowercase letters, digits, and hyphens. afakt never gives an old name to something else |
| `level` | The lowest [security preset](security-presets.md) that fits its grants |
| `disk` | How the disk joins the system. `base-overlay` puts it over the base system. Missing if the add-on is only a grant |
| `requires`, `conflicts` | Names of other add-ons |
| `kernel` | Modules and settings that it needs |
| `services` | Programs that s6 runs. For each, its type, what it comes after, and a check with a time limit that tells when it's ready. A `oneshot` runs once and ends, and a `longrun` keeps running |
| `state` | Folders the services write to. Each has an owner and mode. `scratch` is the only `backing` at first |
| `grants` | What containers get. See [Grants](#grants) |
| `egress` | Destinations that it needs at its start and during use. This is information for people and policy. `view` shows it |

- **Unknown fields and grant types are errors.** That goes for the build and for the guest.
- **An add-on takes no arguments.** One that needs a variant gets a second name, or a field in the spec with a design of its own. What people run is then always what the tests ran.
- **The manifest has no commands in it.** The build compiles the services into the VM image, and the manifest only refers to them.
- **Containers can read it** at `/.afakt/addons/NAME.json`. A tool can see there what it got.

## Disk

An add-on's files are on a read-only disk with the [`erofs`](https://docs.kernel.org/filesystems/erofs.html) file system, which is part of the signed VM images. The host attaches it at boot, and only for workloads that ask for the add-on.

The guest puts the disk into the file system of the virtual machine, as a layer over the base system. With more than one add-on, the disks go on in the order of their names. That order never decides anything, because two disks with the same file fail the build. Containers don't see it. They only get what the grants give them.

Kernel modules are never on this disk. They come with the kernel of the VM image, because a module only fits its own kernel. The build fails when that kernel lacks a module from a manifest. In afakt's own kernel, those for Docker are in the `docker` pack, and a boot [loads the packs that the host names](vm-images.md#modules).

## Start

| Step | When | What happens |
| --- | --- | --- |
| 1 | Build | Add the add-ons from `requires`. A missing name or a circle fails the build, and so do two disks with the same file |
| 2 | `create` | Check conflicts, the level, and policy. Two add-ons can't have the same service, `state` folder, or target of a grant. Any worker of the right version can get every add-on, so this isn't a condition for the [choice of the worker](scheduling.md) |
| 3 | Boot | The supervisor attaches the disks, and the guest mounts them |
| 4 | Boot | s6 starts the services, after those of the base system and in the order of `after` |
| 5 | Boot | The proxy waits until each check for readiness passes |
| 6 | Boot | The guest agent creates the containers, with their [grants](#grants) |

If a check doesn't pass within its timeout, the start fails with `addon-not-ready` and the name of the add-on. A workload gets every add-on in its list or doesn't start. afakt never leaves one out with a warning.

**A service that crashes later** starts again through s6. The condition `AddonsReady` is false until its check passes.

**Add-ons end with the virtual machine,** when the [instance](instances.md) ends. Containers that somebody started through Docker end then too. Their files and Docker's images are add-on data, so the [next instance](instances.md#what-survives) has them, after [a trial](instance-trials.md). Docker starts a container again by itself if it has a restart policy of its own.

A workload with add-ons can't use a virtual machine from the general warm pool if the disk has to be there at boot. A worker can keep warm ones with a common set, such as Docker alone (proposed).

## Grants

A grant is what a container gets from an add-on. These are all the types, and adding one is a change to afakt with a review of its own.

| Type | The container gets | Needs at least |
| --- | --- | --- |
| `socket` | A socket of the virtual machine, with its group, and the permission to connect. On kernels with [Landlock](https://docs.kernel.org/userspace-api/landlock.html) version 9 or later, that includes a rule for the socket | The `level` of the add-on |
| `mount` | A folder from the add-on's disk, to read and run programs from | `Strict` |
| `scratch` | A folder on the scratch disk, for a cache of the add-on | `Strict` |
| `device` | One device | `Privileged` |
| `procfs` | Rights for nested sandboxes, as one fixed set | `Privileged`, until somebody has measured what's enough |

**The default container gets the grants,** unless a container lists the add-on. Then only the containers that list it get them (proposed):

```yaml
addons: [docker]
containers:
  - {name: main, image: "ghcr.io/example/tools:1"}
  - {name: packager, image: "ghcr.io/example/packager:1", addons: [docker]}
```

Here, only `packager` can use Docker. For `main` to use it too, `main` has to list it as well. Init containers and sidecars never get a grant without asking. A container that lists an add-on which the workload doesn't have makes the spec invalid. The editor and debug containers can't get grants. A debug container can still see those of the container that it looks into, through `/proc`.

Grants from two add-ons add up. If both want the same path, that's a conflict.

**The guest agent applies the grants.** In [`container.create`](vm-control-api.md#containers), the host sends the names of the add-ons for this container, and nothing about their grants. For each name, the guest agent reads the manifest from its own VM image. It sets the group and the mode of a socket and adds the mounts and devices. It gives [the launcher](container-init.md#the-launcher) the Landlock rules. The host has read the same manifest from the signed set, so both know the same grants.

## Trust

- **An add-on's services run as root in the virtual machine.** Publishing one takes as much trust as publishing the VM image. For that reason, only afakt publishes add-ons (proposed). They're part of the same signed set, and the host checks the signature before it attaches a disk. A project puts its own needs into an image or a sidecar.
- **Each worker reports which add-ons it has for its architecture and hypervisor.** The server only places a workload where every one of them exists, and otherwise refuses it before anything boots.
- **The set has one version.** The disk, the services, and the kernel belong together, and the tests boot them together. An add-on has no version of its own, and a spec can't ask for one. The [`status` of each instance](instances.md#spec-and-status) records what it got, with the digest of the disk and the version of the software in it, such as `docker 29.10.2`. `view` shows that.
- **A later instance can get a newer add-on,** because it boots from the current VM images (proposed).
- **A new version of an add-on has to read the data of the older one.** If it can't, its release says so, and the next instance starts with empty data for it. afakt never goes back to an older version on the same data.
- **Policy decides who may use one.** A grant raises the security level of its container. The check for `workloads.create` sees that level and also the names. A policy can allow `Privileged` and still refuse `docker`. For an agent, the `max` in its profile has to cover the add-on.
- **The host is no less safe with an add-on.** Root in the guest was always possible, and the virtual machine is still the boundary. Inside, there's a difference: a container with Docker's socket controls the whole guest, and with it all other containers of that workload.
- **Network access doesn't change.** `egress` in a manifest opens nothing. The images that Docker pulls go through the same checks as other traffic. If policy blocks a destination from `at_start`, `create` prints a warning, because the add-on can't become ready.
- **An update of the VM images can change an add-on.** The release notes show the difference between the manifests. A new grant, a higher level, or a new destination needs an explicit approval in the review.

## Docker

| Part | Value |
| --- | --- |
| Contents | Docker Engine with `buildx` and Compose, and a client for Testcontainers |
| Disk | 93.7 MB on arm64 and 100.7 MB on amd64, in a test build |
| Service | `dockerd`, after containerd |
| Data | `/var/lib/docker` on the scratch disk. The [next instance](instances.md#what-survives) has it too, after [a trial](instance-trials.md) |
| Grant | `/var/run/docker.sock`, with mode 0660, for the group of the run user |
| Level | `Privileged`, because the socket gives root in the virtual machine |

- **Containers that Docker starts aren't containers of the workload.** `view` doesn't list them, restart policies and security presets don't apply to them, and they end with the virtual machine.
- **Their traffic counts like any other of the workload.** While a launch runs, it's the launch's, because a connection doesn't show the host which program in the guest made it. The process information that the guest reports shows Docker's program, and not the launch.
- **It fits development containers that expect Docker in Docker.** They find the socket at the usual place, and don't need to start a daemon of their own. afakt doesn't run the start script of the [Docker-in-Docker Feature](https://github.com/devcontainers/features/tree/0eba3ba986dfe43c13cf9adb780f8c9d74055bae/src/docker-in-docker), which would try that.
- **Its images fill the scratch disk.** A full disk makes a pull fail. It doesn't stop the guest, whose own files are on another disk.
- **Docker or Podman without root isn't an alternative.** Neither works in a launch, so the add-on only has the daemon that runs as root.

## Errors

| Error | Meaning |
| --- | --- |
| `addon-unknown` | No VM image has an add-on with this name |
| `addon-unavailable` | It exists, but not for this architecture or hypervisor on any worker |
| `addon-conflict` | Two add-ons exclude each other, or want the same service, path, or folder |
| `addon-not-ready` | The check for readiness ran out of time |
| `security-not-allowed` | Policy or the profile doesn't allow the level that a container gets with it |

## Tests that have to pass

- `dockerd` starts from the manifest alone. Nothing in the guest agent knows the name Docker.
- The socket works in the container that asked for it, and doesn't exist in the others.
- A check that runs out of time fails the start with `addon-not-ready` and the right name.
- In the next instance, Docker still has its images and its stopped containers.
- On a kernel with Landlock version 9 or later, a launch can connect to the socket only with the grant.
- The build fails for an unknown field, an unknown grant type, a missing name in `requires`, a circle, and a missing kernel module.

## In the first iteration

On `main`, local workloads have no add-ons, and a spec with `addons` isn't possible yet. The images on `main` don't have a disk with Docker either. They have most of the kernel modules that Docker loads, in the `docker` [pack](vm-images.md#modules). A local workload doesn't load that pack.

Add-ons come after network access and after s6, which runs their services.

## Open questions

- **May anyone else publish add-ons?** Recommendation: only afakt, for now. Another publisher needs a second signature in the trust policy of the VM images.
- **Do add-ons need versions of their own?** Recommendation: no. The VM image's version covers them, and other combinations have no tests.
- **What does Bazel's sandbox need at least?** With the one change that works so far, root in the container can write to the network settings of the guest's kernel, and sees the whole `/proc`. Recommendation: `Privileged` until a narrower change passes the tests. Workloads that can't have that use `--spawn_strategy=processwrapper-sandbox`, which works without the add-on.
- **How long does Docker take to start?** Nobody has measured it under s6. Recommendation: keep the timeout of 30 seconds until then.
