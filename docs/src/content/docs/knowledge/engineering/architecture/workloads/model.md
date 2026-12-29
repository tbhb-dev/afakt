---
type: Architecture
title: Workload model
description: The specification of a workload, and how its containers, volumes, and network fit together in one virtual machine. Defines the terms that the other workload pages use.
x-afakt-id: 01mag7azrped3v7j98jabr98qy
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:13:19Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.346
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-24T08:13:19Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/workload-size.yaml
    - ../../../../../../requirements/supervisor/own-machine.yaml
    - ../../../../../../requirements/supervisor/workload-fixed-size.yaml
    - ../../security/controls/fixed-machine-size.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload model

A **workload** is one virtual machine with one or more containers in it. Its containers share the network, the workspace, and the lifetime of the machine, and they use the same memory. afakt runs a test, a build, an app with its database, or a coding agent in a workload.

A unit like this exists because afakt runs code that nobody has read. Containers alone share the kernel of their host, and a program that breaks that kernel controls the host. In a workload, programs meet a kernel of their own. **That makes the virtual machine the security boundary.** Inside it, containers give programs the files and tools they expect, and don't protect the host.

Each virtual machine serves one workload, and never another one. It stops when the workload's command has ended. The files stay on the host, and a `start` boots a new machine on them.

![On the host, the supervisor afakt-workload boots the virtual machine and shares a pipe with its child afakt-workload-proxy. In the virtual machine, s6 runs the guest agent, containerd, and the services of add-ons. The guest agent opens the guest connection to the proxy. It has containerd create, start, and stop the containers: init containers, sidecars, main containers, and afakt's own editor and debug containers. The containers mount volumes.](./model.d2)

## Terms

All workload pages use these words in this sense.

### Parts of a workload

| Term | Meaning |
| --- | --- |
| **Workload** | One spec, its containers, and their disks on one host, from creation to termination, with the record of it. It has one virtual machine at a time, and none while it's `exited` |
| **Specification**, or spec | The document that says what one workload runs |
| **Template** | A named resource with versions that fills in part of a spec. See [Templates](#templates) |
| **Main container** | An entry in `containers`. A job ends when its last main container has ended |
| **Init container** | An entry in `init_containers`. It runs to its end before the next one starts |
| **Sidecar** | An init container with `restart_policy: always`. It keeps running beside the main containers |
| **Main process** | The program from the image or from `command`. It's the first process of its container, and the container ends with it |
| **Task** | A process that afakt starts in a container, with its log. The main process is one, and so is each command from `exec` |
| **Launch** | A term of the agents layer. See [Agent execution](../agents/execution.md#terms) |
| **Volume** | Named storage that containers mount |
| **Scratch** | Storage that ends with the workload. `/tmp` is on it |
| **Workspace** | The files that afakt keeps after the workload: `/workspace` and `/output`, with the home folder. A separate resource with its own ID. See [Workspace architecture](../workspaces/index.md) |
| **Builder** | A workload that makes an image: the one that later workspaces of a repository start from, or one for a [development container](security-presets.md#development-containers) |
| **Add-on** | Something in the virtual machine that a container can't bring along, such as Docker. See [Add-ons](add-ons.md) |
| **Preset** | A named set of security settings for a container. See [Security presets](security-presets.md) |

### Programs and connections

| Term | Meaning |
| --- | --- |
| **Worker** | A registered resource through which a server runs workloads on one host. Where a page says that the worker does something, its program does it: [`afakt worker`](../../../terms/afakt-worker.md) |
| **Workload supervisor**, or supervisor | `afakt-workload`, the host process that runs one virtual machine and has its keys |
| **Workload proxy**, or proxy | `afakt-workload-proxy`, the supervisor's child without rights. It reads everything that the guest sends |
| **Reconcile loop** | The part of the proxy that compares the spec with the containers and has the guest agent change what differs. It decides about the start order, restarts, probes, and completion |
| **Guest** | Everything inside the virtual machine. afakt trusts none of it |
| **Guest agent** | `afakt-guest-agent`, the program in the guest that carries out the host's requests |
| **`af`** | The command for agents, inside a container. People use `afakt` |
| **Guest connection** | The HTTP/2 connection from the guest agent to the proxy. Everything between the virtual machine and the host goes over it. See [VM control API](vm-control-api.md) |
| **Control stream** | The stream on the guest connection for requests to the guest agent. Unrelated to the control socket |
| **Supervisor connection** | The connection from the supervisor to the server |
| **Control socket** | The supervisor's private Unix socket, or named pipe on Windows. The worker and the `afakt` command use it |
| **Control key** | The secret that a caller of the control socket has to present. See [Workload identity](identity.md) |
| **Forge** | A service that hosts Git repositories, such as GitHub |

### Life of a workload

| Term | Meaning |
| --- | --- |
| **Lease** | How long a workload may live, and who owns it |
| **Lease generation** | A number that goes up when a workload gets a new owner. The database and the supervisor refuse an older one, so it's a [fencing token](https://martin.kleppmann.com/2016/02/08/how-to-do-distributed-locking.html) |
| **Disk generation** | A number on the workspace that goes up each time afakt saves its disks. It shows which copy is the newest. See [Disk generation](../workspaces/suspend-and-resume.md#disk-generation) |
| **Warm pool** | Virtual machines that a worker has booted in advance. None of them has a workload yet. See [Workload lifecycle](lifecycle.md#warm-pool) |
| **Reservation** | The room that the scheduler keeps on a worker for one start of a workload, with a number. See [Workload scheduling](scheduling.md#the-states-of-a-start) |
| **Claim** | Take something so that nobody else can. A worker claims a reservation before it boots the workload, and it claims a virtual machine from the warm pool |
| **Adopt** | Take over a running supervisor after a restart of the worker |
| **`waiting`** | The first state: no worker has claimed the workload yet |
| **`running`** | The state after the main containers have started |
| **`exited`** | The state after the end of the command, or after a `stop`. The virtual machine is gone, and the disks are still on the host |
| **Suspend** | Pack the workspace of an `exited` workload, store it, and terminate the workload. That frees the space on the host |
| **Resume** | Continue with a suspended workspace, in a new workload. See [Suspend and resume](../workspaces/suspend-and-resume.md) |
| **Termination** | The planned end of a workload. Its virtual machine goes, and its record stays. The command is `delete` |
| **`lost`** | The unplanned end of a workload, such as when its guest or its supervisor stops answering |

[Workload lifecycle](lifecycle.md) describes most of these. [Workload scheduling](scheduling.md) has the reservation and its claim, and [Supervision](supervision.md) has adoption.

### Network and containment

| Term | Meaning |
| --- | --- |
| **Built-in deny list** | The addresses that no rule can open, such as those of the host. See [Network egress](network-egress.md) |
| **Published port** | A record on the server that opens one port of a workload for specified people. See [Network ingress](network-ingress.md) |
| **Port forward** | A port on your own computer that leads to a port in a workload |
| **Preview** | A port in a workload that opens in a browser, at an address of its own |
| **Egress block** | The network of a workload is off, and the workload runs on. See [Containment](containment.md) |
| **Quarantine** | afakt cuts a workload off from everything and pauses it, because an attacker may control it |

## The specification

A spec describes one workload. afakt fills in the defaults and stores the result with the workload, so a record always shows what ran.

The shortest spec is `type: empty`. This one runs a test with a database beside it:

```yaml
type: job
resources: {vcpus: 4, memory: 8GiB}
lease: {ttl: 4h, idle_timeout: 30m}
active_deadline: 1h
volumes:
  - {name: workspace, workspace: {}}
  - {name: pgdata, scratch: {}}
  - {name: gomod, image: {ref: "ghcr.io/example/gomod:1", digest: "sha256:DIGEST"}}
init_containers:
  - name: db
    image: docker.io/library/postgres:18
    restart_policy: always
    ports: [5432]
    env: [POSTGRES_PASSWORD=test]
    startup_probe: {tcp: 5432}
    mounts: [{volume: pgdata, path: /var/lib/postgresql}]
  - name: migrate
    image: ghcr.io/example/tools:1
    command: [make, migrate]
    working_dir: /workspace
    mounts: [{volume: workspace, path: /workspace}]
containers:
  - name: main
    image: ghcr.io/example/tools:1
    command: [make, test]
    working_dir: /workspace
    env: [CI=1]
    mounts:
      - {volume: workspace, path: /workspace}
      - {volume: gomod, path: ~/go/pkg/mod}
```

The database `db` is a sidecar and starts first. When its port accepts connections, `migrate` runs. If that ends with exit code 0, `main` starts.

### Fields of the workload

| Field | Meaning | Without it |
| --- | --- | --- |
| `type` | The purpose of the workload. See [Types](#types) | Required |
| `resources` | `vcpus`, `memory`, and `disks`. See [Resources](#resources) | The template decides, and then the server's configuration |
| `worker_selector` | Labels that the worker must have, such as `os` and `architecture`. See [Needs of a workload](scheduling.md#needs-of-a-workload) | Any worker fits |
| `priority` | `low`, `normal`, or `urgent`. The place on the waiting list | `normal` |
| `lease` | `ttl` and `idle_timeout`. See [Lease](lifecycle.md#lease) | The server's defaults |
| `workspace` | `repository` as `OWNER/NAME`, and `ref`, a branch, tag, or commit. See [Workspace contents](../workspaces/contents.md#sources) | A [workspace without a repository](../workspaces/contents.md#a-workspace-without-a-repository), which starts empty. Without `ref`, the default branch |
| `llm_profile` | The model account that its requests go through. See [Network credentials](network-credentials.md) | No access to models |
| `security` | The confinement of every container. See [Security presets](security-presets.md) | The type decides |
| `addons` | Names of [add-ons](add-ons.md), up to 16 | None |
| `restart_policy` | `never`, `on-failure`, or `always` | The type decides |
| `termination_grace` | Time between `TERM` and `KILL` at a stop, up to 60 seconds (proposed) | `10s` |
| `active_deadline` | The longest time that the workload may run, counted from the [worker's claim](scheduling.md#from-the-reservation-to-the-start) of the start | Only the lease ends it |
| `default_container` | The container that `exec`, `shell`, and `logs` use when nobody names one | The first main container |
| `volumes` | Named storage, up to 128 entries | None |
| `run_files` | References to stored files for `/input` and `/context`, with their paths. See [Volumes](#volumes) | Both folders are empty |
| `files` | Files at other paths, which only a launcher in the server can set. See [Files of a launcher](#files-of-a-launcher) | None |
| `init_containers`, `containers` | Up to 128 entries each | See [Types](#types) |

### Fields of a container

| Field | Meaning |
| --- | --- |
| `name` | Unique among all containers of the workload. Lowercase letters, digits, and hyphens, up to 63 characters. Commands, routes, logs, and cgroups use this name |
| `image` | An image reference. Without it, the default of the [type](#types) |
| `command`, `args` | Replace the `Entrypoint` and the `Cmd` of the image. They don't go through a shell |
| `hold` | Keep the container open without a command, for `exec` and `shell` |
| `env`, `working_dir` | Variables as `NAME=value`, which replace the image's variables of the same name, and the folder to start in |
| `tty`, `stdin` | Give the main process a terminal, or keep its input open for `attach` |
| `input` | A reference to [stored content](launchers.md#content-stays-out-of-workflows) that the main process gets as its whole input. It excludes `stdin` |
| `user` | Who runs the main process: `image` (the image's own user), `run` (1000:1000), or `root`. See [User of the main process](#user-of-the-main-process) |
| `mounts` | Entries with `volume`, `path`, and `read_only` |
| `ports` | Ports for the Transmission Control Protocol (TCP) that the container listens on. This publishes nothing, and there's no port on the host |
| `restart_policy` | Replaces the policy of the workload. On an init container, `always` makes a sidecar |
| `startup_probe`, `readiness_probe` | See [Probes](#probes) |
| `resources` | `vcpus` and `memory` limits inside the virtual machine |
| `security` | Replaces the workload's setting for this container. afakt doesn't merge the two |
| `addons` | The add-ons that this container may use. If no container lists an add-on, only the default container can use it. Once any container lists an add-on, access narrows to the containers that list it (proposed). See [Add-ons](add-ons.md#grants) |

### Rules

- **afakt refuses unknown fields.** A field appears in the schema together with the code that obeys it. Accepting a `security` setting that nothing applies would be worse than an error.
- **Units are part of the value,** as in `4h`, `1h30m`, or `8GiB`. A duration uses `ms`, `s`, `m`, and `h`, and a size uses `B`, `KiB`, `MiB`, `GiB`, and `TiB`. Numbers are whole: `1536MiB` works and `1.5GiB` doesn't.
- **An empty `command` differs from a missing one.** Empty removes the command of the image, and missing keeps it.
- **A path starts with `/` or `~/`,** and has no `..` part. `~/` stands for the home folder of the container's user.
- **A mount refers to an entry in `volumes`.** Paths are unique among the mounts of a container, and names are unique among the volumes.
- **An init container can't be the default container.**
- **Only the main container of an `empty` workload has `hold`.** There it's always true. The spec can leave it out, but can't set it to false. [`start --hold`](lifecycle.md#start) keeps any workload open for one boot, and doesn't change the spec.
- **afakt resolves a tag to a digest once,** when it creates the workload. A restart never picks up a newer image. An `image` volume always needs a digest.
- **Containers are final at creation.** An image arrives as a disk that the host attaches, because the guest can't pull one. The exceptions are `editor` and `debug-ID`, which afakt adds on request. A spec can't use those names. A later `start` can have another command (proposed), but no other image.

### Limits

| What | Limit |
| --- | --- |
| The document | 256 KiB, 16 levels of nesting, and 4,096 values |
| Entries in a list | 128. For add-ons, 16 |
| Virtual CPUs | 1 to 1,024 |
| Memory | Up to 1 TiB |
| A duration | More than zero, and up to 365 days, unless a field has a lower limit |
| A path | 4,096 characters |
| An argument, a variable | 65,536 and 32,768 characters |
| An image reference | 512 characters |

These numbers only bound the document. Policy sets the real ones for containers, CPUs, and memory.

afakt checks the size first. Then it checks for excess nesting or values, duplicate names in an object, and invalid UTF-8. The schema comes next, and then the preceding rules. A document that breaks the schema doesn't get to the rules, so a second try can show new problems. afakt reports up to 64 of them at once, each with its place in the document:

```text
/containers/0/mounts/0/volume: names no volume
```

### Templates

A **template** is a separate resource that fills in part of a spec. It belongs to a project or to the whole server, and has a name and versions. Publishing a version makes it final.

- **Fields.** They're the same as in a spec, and a template can leave out any of them.
- **Order.** The template's fields come first, then those of the caller's file, and then the flags. A list from the caller replaces the whole list of the template. afakt doesn't merge lists by name.
- **Worker selectors add up,** because each is a condition. If a template and a caller have different values for the same label, afakt refuses the spec.
- **Record.** The workload stores the filled-in spec, with the name, version, and digest of the template beside it. The settings that the server worked out, for security and add-ons, are there too. A new version doesn't change existing workloads.
- **Policy.** The policy check reads the filled-in spec, so a template can't get around a rule.
- **Home folder.** A template's paths start with `~/` because it doesn't know the user of the image.

A template is the right place for what a kind of project always needs. One for Bazel puts a scratch volume at `~/.cache/bazel`, and one for projects with Docker lists the add-on.

### Specs of agents

A workload spec has no fields for agents. Instead, an [agent spec](../agents/execution.md#the-agent-spec) can contain a workload spec, as a Kubernetes [Job](https://kubernetes.io/docs/concepts/workloads/controllers/job/) contains the template of its pod. The agents layer fills in the rest, such as the command and the security settings, and creates an ordinary workload.

## Types

The type sets the defaults and can't change later.

| Type | Main containers | Ends | `restart_policy` | Security preset |
| --- | --- | --- | --- | --- |
| `empty` | One without a command, for `exec` and `shell` | At a stop, or after a time without use | None | `standard` |
| `job` | One or more, each with its command | When every main container has ended | `never` | `standard` |
| `app` | One or more | At a stop | `always` | `standard` |
| `temporal-worker` (proposed, `worker` in the code) | One, with a [Temporal worker](https://docs.temporal.io/workers) | At a stop | `always` | `standard` |

An `empty` workload can omit `containers`. afakt then adds one named `main`.

**There's no type for agents.** An agent runs in a `job` with the `strict` preset, and the [agents layer](../agents/execution.md#the-agent-spec) sets that.

**An end leaves a workload `exited`.** It has no virtual machine, but its files stay. The lease or a `delete` terminates it.

Containers without an image get the public `base-ubuntu` (proposed). The image with the harnesses is a default of the agents layer. See [Container images](container-images.md#images-with-agents).

**A `job` completes by itself,** and so does an `app` or a `temporal-worker` whose `restart_policy` isn't `always`. All others end at a stop, when their lease runs out, or as `lost`. [Workload lifecycle](lifecycle.md#exit) has the rules and the exit codes.

## Containers

**The first process of a container is its command,** as in Docker. afakt doesn't put a program of its own around it. When the command ends, the container ends, and everything that `exec` started in it does too. [`catatonit`](https://github.com/openSUSE/catatonit), a small program that only waits, keeps a container without a command open. [Container processes](container-init.md) describes both, and what a command as first process has to take care of. **When the last main container has ended permanently, the virtual machine stops.** The files stay, and [Workload lifecycle](lifecycle.md#exit) has the steps.

**Order.** The reconcile loop starts containers in this order:

1. The init containers start one at a time, in the order of the spec. A plain one has to end with exit code 0 before the next starts.
2. A sidecar lets the next one start as soon as its startup probe passes. Without a probe, that's at once.
3. All main containers start together.

At a stop, the main containers get `TERM` first. The sidecars follow in reverse order. A database then stops after the program that uses it.

Because order matters, sidecars belong in the list of init containers rather than having one of their own. In the preceding example, `migrate` has to start after `db` and before `main`. `view` shows such a container as `sidecar`.

**Restarts.** After a main process ends, afakt starts its container again in the same virtual machine if the policy says so. Files that it wrote are still there, and commands from `exec` have ended. The delay grows from 10 seconds to 5 minutes, and starts over after 10 minutes without a restart. When a plain init container fails, `never` fails the workload, and the other two policies try again.

**The host decides, and the guest carries out.** The reconcile loop runs in the workload proxy, so a local workload has it too, without a worker. The guest agent creates, starts, and stops containers when the host asks, and reports what happened. If the guest made those decisions, it could lie about them. [Supervision](supervision.md) has the loop's place among the processes.

### User of the main process

Commands from `exec` run as the run user, under Landlock. For the main process, the [preset](security-presets.md) decides, because an image can need its own user. `postgres` starts as root and prepares its data folder before changing to a user without rights.

| Preset | User of the main process | Landlock |
| --- | --- | --- |
| `strict` | The run user, 1000:1000, without capabilities | Yes |
| `standard`, `privileged` | The one that the image names | No |

`user` changes that for one container. Root needs `standard`, and the agents layer refuses it for an agent whose profile allows no more than `strict`. Root in a container can become root in the guest, and the virtual machine is still the boundary.

### Probes

| Probe | Question | Effect |
| --- | --- | --- |
| `startup_probe` | Has the container started? | The next container waits for it |
| `readiness_probe` | Is the container ready for work? | Shows in the status |

A probe is either `exec`, a command that passes with exit code 0, or `tcp`, a port that has to accept a connection on localhost. The guest agent makes that connection. afakt has no HTTP probe, because the host has no route into the guest's network. `exec` with `curl` does the same. There's no liveness probe either, so a program that hangs doesn't restart by itself.

Probe results come from the guest. afakt shows them and waits for them, but grants nothing because of one.

### Containers and services

**What the guest needs whatever the spec says is a service** under [s6](https://skarnet.org/software/s6/). What the spec defines runs in a container.

| Program | Runs as | Reason |
| --- | --- | --- |
| containerd, the guest agent, and the steps `early` and `bpf` at the boot | Services. See [VM init](vm-init.md) | Every container needs them |
| `dockerd` and other programs of add-ons | Services | They need rights over the whole virtual machine |
| Main processes | The first process of a container | Supplied by the spec or image |
| `catatonit` | The first process of a container without a command | Something has to hold the container open. afakt puts it there, and the image doesn't have it |
| Commands from `exec` | Further processes in a container | They come from a request |
| The editor | A container with the name `editor` | It has an image, and starts on request |
| A toolbox for debugging | A container with the name `debug-ID` | The same |

The last two are afakt's own containers. A spec can't name them, and the status marks them with `kind`. They're as confined as their purpose allows. [Security presets](security-presets.md#afakts-own-containers) lists the exceptions.

## Volumes

| Kind | Contents | Lifetime |
| --- | --- | --- |
| `workspace` | `/workspace` and `/output` | The workspace. A stop and a suspend keep it |
| `home` | The whole home folder. It starts with a copy of that folder from the default container's image | The workspace. A stop and a suspend keep it. A start can have a new one, as each launch of an agent does |
| `run_files` | `/input` and `/context`, read-only. afakt writes them before the main process starts | One start of the workload |
| `scratch` | A folder that starts with the image's files at that path | The workload. A stop keeps it, and a suspend doesn't |
| `image` | The files of an image, by digest. Unless the mount is read-only, changes go to scratch | The workload |

- **Main containers get the `workspace`, `home`, and `run_files` volumes by default.** Other containers only get what the spec lists, because a database has no use for the source code. The [editor](network-ingress.md#container-of-the-editor) has a home folder of its own.
- **Containers don't share `/tmp` and `/var/tmp`.** Each has its own, on the scratch disk.
- **A scratch volume can hide part of the home folder.** A mount at `~/.cache/bazel` keeps a large cache out of what a suspend saves.
- **afakt doesn't lock the workspace** when more than one container writes to it. The status shows which containers can write.
- **Only the guest agent mounts disks.** The host attaches them (at the boot or later). The guest never fetches an image, so a volume can only use a disk that the worker already has.

[VM disks](vm-disks.md) has the disks behind the volumes, and [Container filesystem](container-filesystem.md) has what a container sees.

### Files of a launcher

A program can need files outside `/input` and `/context`, such as its settings. For that, a launcher passes `files` (proposed). The API of workloads doesn't have this field yet.

| Part | Rule |
| --- | --- |
| Number and size | Up to 32 files and 1 MiB together |
| `path` | Follows the [rule for paths](#rules). The guest replaces a file that's there |
| Content | A reference to stored content, with its digest |
| `owner` | `root` or `run`. A file of `root` gets the mode `0644`, and one of the run user gets `0600` |
| Folders that are missing | The guest makes them with the same owner, and the mode `0755` or `0700` |
| When | Before each start of the main process, in the default container. If the guest can't write a file, the start fails before the process runs |

The guest never follows a symbolic link on the way to a path, because an earlier program may have left one. The main process can't change or replace a file of `root` if every folder on its path belongs to `root` too. In a folder of its own, it could replace the file.

## Resources

**The size of the virtual machine is the size of the workload.** `create` sets it once, before the [search for a worker](scheduling.md#needs-of-a-workload). Defaults come from the template or the server, and never from a worker. Because the host enforces it, a program in the guest can't exceed it. The machine can't grow later. Machines in the warm pool boot before anybody knows the spec. A worker keeps some of each common size and set of images, and picks a matching one (proposed).

Limits on a container are different: the guest's own kernel applies them. They protect the main container from a sidecar that uses too much. Against a hostile guest they do nothing. `afakt workload update -c NAME` changes them while the container runs.

`resources.disks` sets the sizes of the `workspace`, `scratch`, and `home` disks. Each size is a power of two, from 2 GiB (proposed). As first defaults, afakt uses 32 GiB, 64 GiB, and 16 GiB. Nobody has measured yet whether the workspace and home disks fit. On the host, a disk takes up only the space of its data.

## Network

- **All containers share one network.** They reach each other on `localhost`, so two of them can't listen on the same port. `main` reaches a database in `db` at `127.0.0.1:5432`.
- **The virtual machine has no network card,** and the workload has no IP address. Traffic in both directions goes over the guest connection. See [Network egress](network-egress.md) and [Network ingress](network-ingress.md).
- **They share the hostname too,** and memory segments for communication between processes. [Workload identity](identity.md) describes the hostname.
- **Each container has its own process IDs.** Only a debug container joins those of another.
- **Containers that somebody starts through Docker** have Docker's own networks inside the virtual machine. They aren't containers of the workload.
- **Name lookups** of every container go to the guest agent, through `/etc/resolv.conf`.
- **Commands and launches may connect to the declared `ports` of other containers** (proposed). Other ports follow the list in [Container hardening](container-hardening.md#ports). A spec can't declare a port that the guest agent uses.

## Status

afakt's own processes write the status, and callers only read it. It has three parts:

- **`state`** is the workload's place in its life, such as `running` or `exited`. See [Workload lifecycle](lifecycle.md).
- **Conditions** say which parts are ready.
- **Container statuses** have an entry for each container, in the lists `containers`, `init_containers`, and `debug_containers`.

| Condition | True when |
| --- | --- |
| `Placed` | A worker has claimed the workload. Until then, the reason says what it [waits for](scheduling.md#the-states-of-a-start) |
| `GuestReady` | The guest agent has introduced itself |
| `AddonsReady` | All add-ons pass their checks |
| `WorkspaceReady` | The workspace has its files |
| `Initialized` | Each plain init container ended with 0, and each sidecar has started |
| `ContainersReady` | Every main container and sidecar runs, and passes its readiness probe if it has one |
| `Paused` | A `pause` of the whole workload is in force |
| `Debugged` | A debug container has run as root in this workload |

A container status has `name`, `image`, `image_digest`, `state`, `last_state`, `ready`, `started`, and `restart_count`. The state is one of these:

| State of a container | Fields |
| --- | --- |
| `waiting` | `reason` |
| `running` | `started_at` |
| `terminated` | `exit_code`, `reason`, `started_at`, and `finished_at` |

**A container that's `terminated` doesn't mean that the workload is.** The container can start again. If the last main container ended, the workload is `exited`. [Workload lifecycle](lifecycle.md#uses-of-the-terminated-state) compares the states with this name.

`restart_count` counts every restart. The `reason` in `last_state` tells them apart: `policy` if the restart policy caused it, and `requested` if a person did.

**Most of that comes from the guest.** The digest is the only part of a container status that the host knows by itself. The boot, the first contact with the guest, the end of the virtual machine, and the lease are the host's own observations too. Policy and billing use only those.

## Compared with Kubernetes and Docker

The spec takes its field names from a Kubernetes [pod](https://kubernetes.io/docs/concepts/workloads/pods/), and the commands take their verbs from Docker. Where the meaning matches, the name does too: `init_containers`, `restart_policy`, and the container statuses work as in Kubernetes. Kubernetes writes [sidecars](https://kubernetes.io/docs/concepts/workloads/pods/sidecar-containers/) in the same way.

| Subject | Kubernetes or Docker | afakt |
| --- | --- | --- |
| Boundary | Containers share the host's kernel by default | Each workload has its own kernel |
| Address | A pod has an IP address, and Docker can publish a port on the host | Neither exists |
| Creation | Kubernetes starts a pod as soon as it creates it | `create` starts it too, unlike `docker create` (proposed) |
| Cost of a created workload | A created Docker container doesn't use memory | While it waits for a worker, it uses nothing. After that, it uses a virtual machine, and its lease runs |
| Limits | The kernel of the host applies those of each container | The host applies only the size of the virtual machine |
| HTTP probes | `httpGet` | None |
| Images | A node or an engine pulls them, and may pull again | The host fetches them once, before the containers exist |
| After deletion | The record goes too | The record stays |
| Security settings | Single fields | A preset, and fields that change it |

For readers who know how Kubernetes works inside, these parts have the same job:

| Kubernetes, with virtual machines from Kata Containers | afakt |
| --- | --- |
| API server and scheduler | Server |
| Controllers | Workflows in [Temporal](https://docs.temporal.io/), which the server starts |
| kubelet, for the whole node | Worker |
| kubelet, for one pod | The reconcile loop in the workload proxy |
| Shim, one for each pod | Supervisor |
| Agent in the virtual machine | Guest agent. It drives containerd |

**The direction is the reverse, though.** In Kata, the host connects to the agent. In afakt, the guest agent connects to the host, and nothing in the guest waits for a connection from outside.

**afakt doesn't provide the [Container Runtime Interface](https://kubernetes.io/docs/concepts/containers/cri/) (CRI)** of Kubernetes. That interface expects an IP address for each pod, a runtime that pulls images, and one endpoint for a whole node. afakt has none of them. It borrows only what fits. The parts are a separate create and start, a grace period before `KILL`, a restart count, and the log format. An adapter for a whole host could come later, to run the CRI tests against afakt's containers (proposed).

## Agents that a provider runs

[Agent execution](../agents/execution.md#agents-that-a-provider-runs) has the rules, and what needs an answer first.

## When something is wrong

| Situation | Result |
| --- | --- |
| The spec breaks a rule | `create` refuses it, with all the problems in one answer |
| A setting is against policy | `create` refuses it, and the message says which setting |
| It needs something that none of the registered workers has | `create` refuses it with [`no-worker-fits`](scheduling.md#a-spec-that-fits-nowhere) |
| A tag doesn't exist | `create` refuses the spec, because it resolves tags first |
| An image doesn't match its digest, or no registry has it anymore | The [start fails](scheduling.md#a-worker-that-cant-take-a-workload) before the virtual machine boots |
| An add-on doesn't become ready | The start fails before any container exists. See [Add-ons](add-ons.md) |
| A container uses all the memory of the virtual machine | The guest's kernel ends a process. The host doesn't notice |
| A disk is full | The write fails, and the next command can still run and delete files |

## Tests that have to pass

- `db` from the preceding example starts first. `migrate` waits for its probe, and `main` waits for `migrate`.
- `main` reaches `db` at `127.0.0.1`, and both can use a volume that they share.
- A command connects to a port that another container declares. Without the declaration, it can't (proposed).
- A killed sidecar starts again after the delay.
- The last main container ends, and the virtual machine stops. The sidecars get their `TERM` first.

[Security presets](security-presets.md#tests-that-have-to-pass) has the tests with unchanged images.

## In the first iteration

The first iteration runs [local workloads](../../../../manual/explanation/workloads/index.md) on macOS, with `--local` on every command. Linux and Windows follow.

- **A workload has one container.** It runs Alpine Linux. A spec file isn't available yet, and neither are templates, probes, and restarts. `create` can only set the command of the main process.
- **Every workload has 4 virtual CPUs** and 6 GiB of memory.
- **A workload connects to public addresses,** and to its model if it has an LLM profile. `--allow-private` also opens single private IPv4 addresses, each with one port. `--repo` copies a commit into `/workspace`, which starts empty otherwise. Home disks and add-ons come later.
- **`afakt-guest-init` takes the place of s6 and the guest agent.** A small boot script runs before it, and uses s6 for a moment to load kernel modules. After mounting the disks, the script hands over to `afakt-guest-init`, which is then the first process.
- **The virtual machine stops when the command ends.** The supervisor saves its exit status and asks the guest to save its disks. `exec` and `shell` refuse the ended workload. Without a command, `catatonit -P` holds the container open.
- **The guest connection and network access are in `afakt-guest-init`.** Later, s6 becomes the first process and `afakt-guest-agent` runs under it. Add-ons follow, because they need s6.
- **Suspending a workspace and running an agent** come later too.

## Open questions

- **Does a workload have a list of containers?** This page depends on it, but nobody has decided it yet. Recommendation: yes, and start with one container. The same spec then describes one container or more, and its fields don't have to change later.
- **May commands and launches connect to the ports that other containers declare?** Otherwise, each launch has to list a port such as 5672 itself. Recommendation: yes. The author of the spec wrote the port down, and commands still can't connect to the ports of the guest agent. See [Container hardening](container-hardening.md).
- **When does a probe run, and when has it failed?** The spec has no fields for the interval and the number of tries. Recommendation: fixed values at first. When a startup probe hasn't passed after its limit, the container counts as failed, and the restart policy decides.
- **How does afakt store templates, and which commands manage them?** The rules under [Templates](#templates) don't cover the table and the commands. Recommendation: design both before the first `create --template`.
