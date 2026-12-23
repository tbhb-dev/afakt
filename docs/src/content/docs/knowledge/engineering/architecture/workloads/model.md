---
type: Architecture
title: Workload model
description: The specification of a workload, and how its containers, volumes, and network fit together in one virtual machine. Defines the terms that the other workload pages use.
x-afakt-id: 01mag7azrped3v7j98jabr98qy
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:39:14Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T02:39:14Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload model

A **workload** is one virtual machine with one or more containers in it. Its containers share the network, the workspace, and the lifetime of the machine, and they use the same memory. afakt runs a test, a build, an app with its database, or a coding agent in a workload.

A unit like this exists because afakt runs code that nobody has read. Containers alone share the kernel of their host, and a program that breaks that kernel controls the host. In a workload, programs meet a kernel of their own. **That makes the virtual machine the security boundary.** Inside it, containers give programs the files and tools they expect, and don't protect the host.

Each virtual machine serves one workload. afakt deletes it afterwards, and never gives it to another one.

![On the host, the supervisor afakt-workload boots the virtual machine and shares a pipe with its child afakt-workload-proxy. In the virtual machine, s6 runs the guest agent, containerd, and the services of add-ons. The guest agent dials the proxy over the hop. It has containerd create, start, and stop the containers: init containers, sidecars, main containers, and afakt's own editor and debug containers. The containers mount volumes.](./model.d2)

## Terms

All workload pages use these words in this sense.

| Term | Meaning |
| --- | --- |
| **Workload** | One virtual machine's life, from placement to release, and the record of it |
| **Specification**, or spec | The document that says what one workload runs |
| **Main container** | An entry in `containers`. A job ends when its last main container has ended |
| **Init container** | An entry in `init_containers`. It runs to its end before the next one starts |
| **Sidecar** | An init container with `restart_policy: always`. It keeps running beside the main containers |
| **Main process** | The program from the image or from `command`, one for each container |
| **Task** | A process and its children, started by `afakt-container-init` in a container. The main process is one, and so is each command from `exec` and each launch |
| **Launch** | One run of a coding agent in a workload of type `agent` |
| **Volume** | Named storage that containers mount |
| **Workspace** | The files that afakt keeps after the workload: `/workspace` and `/output`, with the home folder. A separate resource with its own ID |
| **Add-on** | Something in the virtual machine that a container can't bring along, such as Docker. See [Add-ons](add-ons.md) |
| **Worker** | The afakt process that manages the workloads on one host for a server |
| **Workload supervisor**, or supervisor | `afakt-workload`, the host process that runs one virtual machine and holds its keys |
| **Workload proxy**, or proxy | `afakt-workload-proxy`, the supervisor's child without rights. It reads everything that the guest sends |
| **Guest** | Everything inside the virtual machine. afakt trusts none of it |
| **Guest agent** | `afakt-guest-agent`, the program in the guest that carries out the host's requests |
| **Hop** | The connection from the guest agent to the proxy |
| **Control socket** | The supervisor's private Unix socket, or named pipe on Windows. The worker and the `afakt` command use it |
| **Control stream** | The stream on the hop for requests to the guest agent. Unrelated to the control socket |
| **Lease** | How long a workload may live, and who owns it |
| **Release** | The planned end of a workload. Its virtual machine goes, and its record stays |
| **Park** | Save the workspace and release the workload, so that a new workload can take over later |
| **Lost** | The unplanned end of a workload, because its guest or its supervisor stopped answering |

## The specification

A spec describes one workload. afakt fills in the defaults and stores the result with the workload, so a record always shows what ran.

The shortest spec is `type: empty`. This one runs a test with a database beside it:

```yaml
type: job
resources: {vcpus: 4, memory: 8GiB}
lease: {ttl: 4h}
volumes:
  - {name: workspace, workspace: {}}
  - {name: pgdata, scratch: {}}
init_containers:
  - name: db
    image: docker.io/library/postgres:18
    restart_policy: always
    startup_probe: {tcp: 5432}
    mounts: [{volume: pgdata, path: /var/lib/postgresql/data}]
containers:
  - name: main
    image: ghcr.io/example/tools:1
    command: [make, test]
    working_dir: /workspace
    mounts: [{volume: workspace, path: /workspace}]
```

### Fields of the workload

| Field | Meaning | Without it |
| --- | --- | --- |
| `type` | The purpose of the workload. See [Types](#types) | Required |
| `resources` | `vcpus`, `memory`, `arch` (`arm64` or `amd64`), and `disks` | The worker's defaults |
| `lease` | `ttl`, counted from creation, and `idle_timeout` | The server's defaults |
| `workspace` | `repository` as `OWNER/NAME`, and `ref` | An empty workspace |
| `profile` | An agent profile. Its defaults apply to commands, and to launches without a profile of their own | None |
| `security` | The confinement of every container. See [Security presets](security-presets.md) | The type decides |
| `addons` | Names of [add-ons](add-ons.md), up to 16 | None |
| `restart_policy` | `never`, `on-failure`, or `always` | The type decides |
| `termination_grace` | Time between `TERM` and `KILL` at a stop, up to 60 seconds (proposed) | `10s` |
| `active_deadline` | The longest time that the workload may run after its start | Only the lease ends it |
| `default_container` | The container that `exec`, `shell`, and `logs` use when nobody names one | The first main container |
| `volumes` | Named storage, up to 128 entries | None |
| `init_containers`, `containers` | Up to 128 entries each | See [Types](#types) |

### Fields of a container

| Field | Meaning |
| --- | --- |
| `name` | Unique among all containers of the workload. Lowercase letters, digits, and hyphens, up to 63 characters |
| `image` | An image reference. Without it, afakt's base image |
| `command`, `args` | Replace the `Entrypoint` and the `Cmd` of the image. They don't go through a shell |
| `hold` | Hold the container open without a main process |
| `env`, `working_dir` | Variables as `NAME=value`, and the folder to start in |
| `tty`, `stdin` | Give the main process a terminal, or keep its input open for `attach` |
| `user` | Who runs the main process: `image` (the image's own user), `run` (1000:1000), or `root`. Without it, the security preset decides |
| `mounts` | Entries with `volume`, `path`, and `read_only` |
| `ports` | Ports that the container listens on. This publishes nothing |
| `restart_policy` | Replaces the policy of the workload. On an init container, `always` makes a sidecar |
| `startup_probe`, `readiness_probe` | See [Probes](#probes) |
| `resources` | `vcpus` and `memory` limits inside the virtual machine |
| `security` | Replaces the workload's setting for this container. afakt doesn't merge the two |
| `addons` | The add-ons that this container may use. Once a container lists one, only the containers that list it can use it (proposed). See [Add-ons](add-ons.md#grants) |

### Rules

- **afakt refuses unknown fields.** A field appears in the schema together with the code that obeys it. Accepting a `security` setting that nothing applies would be worse than an error.
- **Units are part of the value,** as in `4h`, `1h30m`, or `8GiB`. Numbers are whole: `1536MiB` works and `1.5GiB` doesn't. Unless a field has a lower limit, a duration can be up to 365 days. A memory size can be up to 1 TiB.
- **An empty `command` differs from a missing one.** Empty removes the command of the image, and missing keeps it.
- **A path starts with `/` or `~/`,** and has no `..` part. `~/` stands for the home folder of the container's user.
- **A mount refers to an entry in `volumes`.** Paths are unique among the mounts of a container, and names are unique among the volumes.
- **An init container can't be the default container.**
- **afakt resolves a tag to a digest once,** when it creates the workload. A restart never picks up a newer image.
- **Containers are final at creation.** An image arrives as a disk that the host attaches, because the guest can't pull one. The exceptions are `editor` and `debug-ID`, which afakt adds on request. A spec can't use those names.

The limits of 128 entries and 1,024 virtual CPUs only bound the document. Policy sets the real ones.

A spec document has at most 256 KiB. It can nest 16 levels deep and hold 4,096 values. afakt checks these limits first, then the schema, and then the rules in the preceding list. It reports up to 64 problems at once, each with its place in the document:

```text
/containers/0/mounts/0/volume: names no volume
```

### Templates

A **template** is a separate resource that fills in part of a spec. It has a name and versions. Publishing a version makes it final.

- **Order.** The template's fields come first, then those of the caller's file, and then the flags. A list from the caller replaces the whole list of the template.
- **Record.** The workload stores the filled-in spec, with the name, version, and digest of the template beside it. A new version doesn't change existing workloads.
- **Policy.** The policy check reads the filled-in spec, so a template can't get around a rule.

## Types

The type sets the defaults, and it can't change later.

| Type | Main containers | Ends | `restart_policy` | Security preset |
| --- | --- | --- | --- | --- |
| `empty` | One, held open for `exec` and `shell` | At release | None | `standard` |
| `agent` | One, held open for launches | At release | None | `strict` |
| `job` | One or more, each with its command | When every main container has ended | `never` | `standard` |
| `app` | One or more | At a stop or release | `always` | `standard` |
| `worker` | One, with a [Temporal worker](https://docs.temporal.io/workers) | At a stop or release | `always` | `standard` |

An `empty` or `agent` workload can leave out `containers`. afakt then adds one with the name `main`. Its `hold` is always true, and no other container can set it.

## Containers

**The first process of every container is `afakt-container-init`,** not the program from the image. It starts the main process as a task, and it starts each later command the same way. That way, `exec`, output, signals, and cleanup work alike in a holding container and in a database. The container also stays when its main process ends, and a restart runs that process again on the same files. See [Container init](container-init.md).

**Order.** The workload loop starts containers in this order:

1. The init containers start one at a time, in the order of the spec. A plain one has to end with exit code 0 before the next starts.
2. A sidecar lets the next one start as soon as its startup probe passes. Without a probe, that's at once.
3. All main containers start together.

At a stop, the main containers get `TERM` first. The sidecars follow in reverse order. A database then stops after the program that uses it.

**Restarts.** After a main process ends, afakt starts it again if the policy says so. The delay grows from 10 seconds to 5 minutes, and starts over after 10 minutes without a restart. When a plain init container fails, `never` fails the workload, and the other two policies try again.

**The host decides, and the guest carries out.** The loop runs in the workload proxy. The guest agent creates, starts, and stops containers when the host asks, and reports what happened. If the guest made those decisions, it could lie about them. [Supervision](supervision.md) has the loop's place among the processes.

### Probes

| Probe | Question | Effect |
| --- | --- | --- |
| `startup_probe` | Has the container started? | The next container waits for it |
| `readiness_probe` | Is the container ready for work? | Shows in the status |

A probe is either `exec`, a command that passes with exit code 0, or `tcp`, a port that has to accept a connection on localhost. An HTTP probe doesn't exist, because the host has no route into the guest's network. `exec` with `curl` does the same.

Probe results come from the guest. afakt shows them and waits for them, but grants nothing because of one.

### Containers and services

**A program that the guest needs whatever the spec says is a service** under [s6](https://skarnet.org/software/s6/). containerd and the guest agent are services. Programs from the spec run in containers. Add-ons are services too, because their programs need rights over the whole virtual machine.

## Volumes

| Kind | Contents | Lifetime |
| --- | --- | --- |
| `workspace` | `/workspace` and `/output` | The workspace, across parks |
| `home` | The whole home folder. The image of the default container fills it once | The workspace, across parks |
| `run_files` | `/input` and `/context`, the files for a launch, read-only | One launch |
| `scratch` | A folder that starts with the image's files at that path | The workload |
| `image` | The files of an image, by digest, read-only | The workload |

- **Main containers and the editor get the `workspace`, `home`, and `run_files` volumes by default.** Other containers only get what the spec lists, because a database has no use for the source code.
- **Containers don't share `/tmp` and `/var/tmp`.** Each has its own, on the scratch disk.
- **A scratch volume can hide part of the home folder.** A mount at `~/.cache/bazel` keeps a large cache out of what a park saves.
- **afakt doesn't lock the workspace** when more than one container writes to it. The status shows which containers can write.

[Virtual machine disks](vm-disks.md) has the disks behind the volumes, and [Container filesystem](container-filesystem.md) has what a container sees.

## Resources

**The size of the virtual machine is the size of the workload.** `create` sets it once. Because the host enforces it, a program in the guest can't exceed it.

Limits on a container are different: the guest's own kernel applies them. They protect the main container from a hungry sidecar. Against a hostile guest they do nothing.

`resources.disks` sets the sizes of the `workspace`, `scratch`, and `home` disks (proposed). Each size is a power of two, from 2 GiB. As first defaults, afakt uses 32 GiB, 16 GiB, and 16 GiB. Nobody has measured yet whether they fit. On the host, a disk takes up only the space of its data.

## Network

- **All containers share one network.** They reach each other on `localhost`, so two of them can't listen on the same port.
- **The virtual machine has no network card,** and the workload has no IP address. Traffic in both directions goes through the hop. See [Network egress](network-egress.md) and [Network ingress](network-ingress.md).
- **They share the hostname too,** and memory segments for communication between processes. [Workload identity](identity.md) describes the hostname.
- **Each container has its own process IDs.** Only a debug container joins those of another.
- **Commands and launches may connect to the declared `ports` of other containers** (proposed). Other ports follow the list in [Process identity](process-identity.md). A spec can't declare a port that the guest agent uses.

## Status

afakt's own processes write the status, and callers only read it. It has three parts:

- **`state`** is the workload's place in its life, such as `idle` or `exited`. See [Workload lifecycle](lifecycle.md).
- **Conditions** say which parts are ready.
- **Container statuses** have an entry for each container.

| Condition | True when |
| --- | --- |
| `Placed` | A worker has the workload |
| `GuestReady` | The guest agent has introduced itself |
| `AddonsReady` | All add-ons pass their checks |
| `WorkspaceReady` | The workspace has its files |
| `Initialized` | Each plain init container ended with 0, and each sidecar has started |
| `ContainersReady` | Every main container and sidecar runs, and passes its readiness probe if it has one |
| `Paused` | A `pause` of the whole workload is in force |
| `Debugged` | A debug container has run as root in this workload |

A container status has `name`, `image`, `image_digest`, `state`, `last_state`, `ready`, `started`, and `restart_count`. The state is `waiting` with a reason, `running` with a start time, or `terminated` with the exit code, the signal, and both times.

**Most of that comes from the guest.** The digest is the only part of a container status that the host knows by itself. The boot, the first contact with the guest, the end of the virtual machine, and the lease are the host's own observations too. Policy and billing use only those.

## Compared with Kubernetes and Docker

The spec takes its field names from a Kubernetes [pod](https://kubernetes.io/docs/concepts/workloads/pods/), and the commands take their verbs from Docker. Where the meaning matches, the name does too: `init_containers`, `restart_policy`, and the container statuses work as in Kubernetes. Kubernetes writes [sidecars](https://kubernetes.io/docs/concepts/workloads/pods/sidecar-containers/) in the same way.

| Subject | Kubernetes or Docker | afakt |
| --- | --- | --- |
| Boundary | Containers share the host's kernel by default | Each workload has its own kernel |
| Address | A pod has an IP address, and Docker can publish a port on the host | Neither exists |
| Creation | Kubernetes starts a pod as soon as it creates it | `create` starts nothing, as in Docker |
| Cost of a created workload | A created Docker container doesn't use memory | It holds a virtual machine, and its lease runs |
| First process | The program from the image | `afakt-container-init` |
| Limits | The kernel of the host applies those of each container | The host applies only the size of the virtual machine |
| HTTP probes | `httpGet` | None |
| Images | A node or an engine pulls them, and may pull again | The host fetches them once, before the containers exist |
| After deletion | The record goes too | The record stays |
| Security settings | Single fields | A preset, and fields that change it |

## When something is wrong

| Situation | Result |
| --- | --- |
| The spec breaks a rule | `create` refuses it, with all the problems in one answer |
| A setting is against policy | `create` refuses it, and the message says which setting |
| An image doesn't exist, or its digest doesn't match | `create` fails before any container exists |
| An add-on doesn't become ready | The same. See [Add-ons](add-ons.md) |
| A container uses all the memory of the virtual machine | The guest's kernel ends a process. The host doesn't notice |
| A disk is full | The write fails, and the next command can still run and delete files |

## In the first iteration

The first iteration runs [local workloads](../../../../explanation/workloads/index.md) on macOS, with `--local` on every command. Linux and Windows follow.

- **A workload has one container.** It runs Alpine Linux, and a spec file isn't available yet.
- **Every workload has 4 virtual CPUs** and 6 GiB of memory.
- **Network access, repositories, home disks, and add-ons come later.** `/workspace` starts empty.
- **`afakt-guest-init` takes the place of s6 and the guest agent.** A small boot script runs before it, and uses s6 for a moment to load kernel modules. After mounting the disks, the script hands over to `afakt-guest-init`, which is then the first process.
- **The container runs without `afakt-container-init`.**
- **Network access comes next,** inside `afakt-guest-init`. After that, s6 becomes the first process and `afakt-guest-agent` runs under it. Add-ons follow, because they need s6.
