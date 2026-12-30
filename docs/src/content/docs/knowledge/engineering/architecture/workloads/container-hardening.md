---
type: Architecture
title: Container hardening
description: The limits around programs in a container. Covers namespaces, capabilities, the system call filter, users, and the Landlock rules for files and ports, and the gaps in them.
x-afakt-id: 01mag7azt0f75r6q9fhvsjawvc
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:57:50Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T06:34:53Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 15}
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/workload/workspace-writable.yaml
    - ../../../../../../constraints/landlock-no-addresses.yaml
    - ../../../../../../constraints/landlock-single-ports.yaml
    - ../../../../../../constraints/landlock-versions.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Container hardening

Programs in a container can make mistakes, and an agent can run code that someone planted. Container hardening limits what such a program can do to the rest of the guest. That means other tasks, the kernel, and afakt's own programs.

**It isn't the security boundary.** That's the virtual machine. The guest is one trust zone, and no check on the host depends on this page. A program that breaks out of its container controls the guest. It still has no access to the host or to other workloads, and the [network policies](network-policies.md) apply to it as before.

Hardening still helps. It stops accidents, such as an agent that ends the wrong process. It also makes an attack harder, and a refused call can be the first sign of one.

[Workload model](model.md) defines the other terms.

![What a program does passes one layer after another. The first is the task, with its user, the flag against new privileges, and Landlock. Next is the container, with namespaces, capabilities, the system call filter, and masked paths. Its root can be read-only. After that comes the virtual machine, which is the security boundary. A connection to the outside also has to pass the network policies on the host.](./container-hardening.d2)

## Layers

| Layer | What it does | Set by |
| --- | --- | --- |
| Namespaces | Hide other containers' processes and files | containerd, for the container |
| Capabilities | Divide up the power of root, and take most of it away | `runc`, for each task |
| System call filter (seccomp) | Refuses kernel functions that a container doesn't need | containerd, for the container |
| Masked and read-only paths | Protect kernel settings in `/proc` and `/sys` | containerd, for the container |
| User | Without root, a task can't change files of root | `runc`, for each task |
| `no_new_privs` | Makes `sudo` and other `setuid` programs useless for an attack | `runc`, for each task |
| Landlock | Limits files, ports, sockets, and signals | [afakt's launcher](container-init.md#the-launcher), for each task |

Which layers a container has depends on its preset. This page describes the layers, and [Security presets](security-presets.md) lists the settings for `Strict`, `Standard`, and `Privileged`.

**Every launch and every command from `exec` or `shell` runs under Landlock,** in every preset. A main process does so in `Strict` only, and so does a [hook](security-presets.md#development-containers) of a development container (proposed).

### Namespaces

Each container has its own mounts, process IDs, and cgroup. All tasks of a container are in that one cgroup, and none can leave it, because `/sys/fs/cgroup` is read-only. The containers of a workload share the network, the hostname, and shared memory between processes. [Workload model](model.md) says why.

There's no user namespace. Root in a container is root in the guest, with fewer capabilities. User namespaces would also need mapped owners on the workspace and home disks.

### Capabilities

Linux divides the power of root into [capabilities](https://man7.org/linux/man-pages/man7/capabilities.7.html). containerd and Docker both give a container [the same 14](https://github.com/containerd/containerd/blob/fcd43222d6b07379a4be9786bda52438f0dd16a1/pkg/oci/spec.go), and this page calls them the default capabilities:

`AUDIT_WRITE`, `CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `FSETID`, `KILL`, `MKNOD`, `NET_BIND_SERVICE`, `NET_RAW`, `SETFCAP`, `SETGID`, `SETPCAP`, `SETUID`, `SYS_CHROOT`

Only a main process that starts as root in `Standard` or `Privileged` has any. Launches, commands, and `catatonit` get none, and their bounding set is empty too. That includes a launch as root (proposed). afakt has no process in the container that needs more. It can still use the files that belong to root, as far as Landlock allows.

### System call filter

The filter is the [default profile of containerd](https://github.com/containerd/containerd/tree/fcd43222d6b07379a4be9786bda52438f0dd16a1/contrib/seccomp), without changes. Docker's [default profile](https://docs.docker.com/engine/security/seccomp/) has the same origin. It refuses these, among others:

- **New user namespaces,** through `clone` and `unshare`. They're a common start of attacks on the kernel. Some programs need them for a sandbox of their own, as [Programs that need changes](#programs-that-need-changes) says.
- **`io_uring`.** This interface has a long history of security bugs. Most programs use something else if it's missing.
- **Kernel modules, mounts, and tracing the kernel.**

A spec can't bring its own profile. The choice is between the default and none, and none makes the container `Privileged`.

### Masked paths

Some files in `/proc` and `/sys` say too much about the kernel, or change it. The [defaults of containerd](https://github.com/containerd/containerd/blob/fcd43222d6b07379a4be9786bda52438f0dd16a1/pkg/oci/spec.go) cover them:

| Treatment | Paths |
| --- | --- |
| Masked: a program sees an empty file or folder | `/proc/acpi`, `/proc/asound`, `/proc/kcore`, `/proc/keys`, `/proc/latency_stats`, `/proc/sched_debug`, `/proc/scsi`, `/proc/timer_list`, `/proc/timer_stats`, `/sys/devices/virtual/powercap`, `/sys/firmware` |
| Read-only | `/proc/bus`, `/proc/fs`, `/proc/irq`, `/proc/sys`, `/proc/sysrq-trigger`, and `/sys` with `/sys/fs/cgroup` |

The guest's kernel settings apply to all containers, and one container can't change them for the others.

### Users

| User | ID | Who runs as it |
| --- | --- | --- |
| The run user | 1000, group 1000 | Launches, commands from `exec` and `shell`, main processes in `Strict`, and `catatonit` |
| The image's user | From the image | Main processes in `Standard` and `Privileged` |
| Root | 0 | A main process, if its preset allows it. A launch, if somebody asks for it there and the agent's profile allows it (proposed) |

The home disk belongs to the run user. The workspace belongs to the [user and group of the default container's main process](../workspaces/volume.md#the-volume). A main process with another ID can't write to `/workspace`, unless its group can. Mounts that map the owner could solve that later.

## Landlock

[Landlock](https://docs.kernel.org/userspace-api/landlock.html) is a part of the Linux kernel. A process gives it a list of allowed files and ports, and from then on the kernel refuses everything else that Landlock knows. Children of the process get the same limits, and no process can remove them.

A small [launcher](container-init.md#the-launcher) applies the rules in the container, right before the program starts. It already runs with the user and the limits of the task. The program then replaces it, so signals and exit codes work as before.

**These don't run under Landlock:**

- Main processes and hooks in `Standard` and `Privileged`
- `catatonit`, which holds a container without a command open. It doesn't read any input or open any file
- afakt's own steps, such as collecting the output. The guest agent does them from outside the container, and no call can request a command without Landlock
- [Debug containers](command-execution.md#debug-containers), and the [editor's container](network-ingress.md#container-of-the-editor). A terminal that somebody opens in the editor is a command, and has the rules
- Containers that a task starts through Docker

**A launch as root does run under Landlock.** It can't write to `/etc` or `/usr/local/bin`.

**A launch never gets a network namespace of its own.** Such a namespace starts with the kernel's defaults, so the port range in [Kernel settings](#kernel-settings) wouldn't apply. The guest agent wouldn't listen there either.

### Kernel versions

Landlock's version is the number of its Application Binary Interface (ABI), and each kernel has one. afakt restricts every kind of access that the kernel's version knows. Without a rule, such an access fails. Below ABI 6, no task starts, and afakt doesn't fall back to fewer limits.

| ABI | What it adds | Without it |
| --- | --- | --- |
| 6 | Limits for signals and abstract sockets. Files and TCP are older | The task doesn't start: `landlock-unavailable` |
| 9 | Connecting to Unix sockets by path | A task can connect to each socket that it can see |
| 10 | User Datagram Protocol (UDP) | A task can send UDP to any port |

afakt's own [guest kernel](vm-images.md) has to have ABI 10 or later, so nothing is missing there. On Windows, a workload with a GPU uses Microsoft's kernel, which has ABI 7. The last two rows apply there.

### Files

Launches always get the narrow rules. Commands get the narrow rules in `Strict`, and the wide ones in `Standard` and `Privileged`.

**Narrow rules:**

| Right | Paths |
| --- | --- |
| Read and run | `/usr`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/etc`, `/opt`, `/proc`, `/mnt/workload/input`, and in `/.afakt` the folders `bin`, `ca`, and `addons`. The [harness](container-images.md#images-with-agents) is in the image, under `/opt` (proposed) |
| Read | `/sys/devices/system/cpu` and `/sys/fs/cgroup`. Go and Node.js look there for the number of CPUs |
| Everything | `/workspace`, `/mnt/workload/output`, `/tmp`, `/var/tmp`, `/dev/shm`, the folder in `XDG_RUNTIME_DIR`, and the home folder |
| As mounted | Each volume in the container's `mounts`. A read-only volume gives the right to read and run |
| Everything | The folders in `writePaths`, a field of the [spec](security-presets.md#in-the-spec) |

**Wide rules** allow reading, writing, and running in every folder at the top of the container, apart from `/.afakt`, `/dev`, `/proc`, and `/sys`. For those four, the narrow rules apply. In `Privileged`, `/proc` and `/sys` are open too.

- **Landlock rules only add rights.** A rule for `/` couldn't leave out `/.afakt`. For that reason, the launcher lists the folders when a task starts and adds a rule for each. A task can't create another folder at the top.
- **The launcher never follows a link to a folder that a task may write to.** Root in a container could otherwise put a link to `/etc` in its place. If a work folder such as `/var/tmp` is a link, the task doesn't start. At the top of the container, the launcher skips links such as `/bin`, because the folder behind it has a rule of its own.
- **A volume in the home folder doesn't need a rule of its own.** The rule for the home folder covers it, because Landlock's rules [follow bind mounts](https://docs.kernel.org/userspace-api/landlock.html#bind-mounts-and-overlayfs). Anywhere else, the mount brings its rule. For an image volume, which is an overlay, a test still has to show this.
- **The stricter side wins.** A program in `/dev/shm` can't run, although Landlock allows it, because the mount has `noexec`.
- **The launcher skips a path that doesn't exist** (proposed). Alpine has no `/lib64`, and a sidecar may have no `/workspace`. A missing rule only makes the limits tighter.
- **Landlock comes on top of file permissions.** The run user still can't write to `/etc` in `Standard`, because the files there belong to root.
- **The logs of tasks aren't in the container at all.** The guest agent keeps them on the guest's system disk.

### Devices and terminals

| Device | Right |
| --- | --- |
| `/dev/null`, `/dev/zero`, `/dev/full` | Read and write |
| `/dev/random`, `/dev/urandom` | Read |
| `/dev/tty`, `/dev/ptmx`, and the task's own terminal | Read, write, and control |
| `/dev/kvm`, `/dev/net/tun`, GPU devices | Only with the [add-on](add-ons.md) that brings them |

**A task can't open a new terminal.** `/dev/pts` has the terminals of all tasks, and they all belong to the run user. A rule for the folder would let one task read and write the terminals of the others. This makes `script`, `expect`, and `tmux` fail in a launch or a command. `afakt workload exec --tty` works, because `runc` opens that terminal before the launcher applies the rules.

### Sockets and signals

- **Signals and abstract Unix sockets** only work inside the same task. A command can't end the agent, and the agent can't end a command.
- **Unix sockets with a path** work inside the same task too. Examples are an SSH connection that Git shares between calls, and the agent of `gpg`. Another task can't use them. The only other socket is the one of an add-on, such as Docker's. The add-on has a rule for `/var/run/docker.sock` and one for `/run/docker.sock`, because Landlock checks the path behind a link.

### Ports

Landlock knows ports, and no addresses. One rule for a port covers the guest itself and the internet. Which addresses a workload can reach is up to the [network policies](network-policies.md) on the host. Landlock looks at the port that the program asked for, before the guest agent [redirects the connection](process-identity.md#order-with-landlock).

**The default list has the name `common`.** A task can connect to these ports over TCP, and send UDP to them:

| Group | Ports |
| --- | --- |
| Web | 80, 443, 8443 |
| SSH and Git | 22, 9418 |
| DNS | 53, 853 |
| Databases | 1433 (SQL Server), 1521 (Oracle), 3306 (MySQL), 5432 (PostgreSQL), 9042 (Cassandra), 27017 (MongoDB) |
| Caches | 6379 (Redis), 11211 (Memcached) |
| Mail | 25, 465, 587, 110, 995, 143, 993 |
| Debuggers | 2345 (Go), 5678 (Python), 9222 (Chrome), 9229 (Node.js) |
| Development | 3000 to 3010, 4000 to 4010, 5000 to 5010, 5173, 8000 to 8010, 8080 to 8090, 9000 to 9010 |
| Ephemeral ports | 60000 to 61023 |

Ports that a container declares in the spec join this list for all launches and commands of the workload (proposed). The list has no message brokers, such as RabbitMQ on 5672, Kafka on 9092, or NATS on 4222. A sidecar with one works without another setting, if its spec declares the port. For one outside the workload, the profile adds the port.

**A server in a task can listen on** the ports for development, databases, caches, and debuggers, and on the ephemeral ones. That way, a local database works on the port that its clients expect. It can also ask for port 0, which means that the kernel picks one. For UDP, port 0 is the only choice. A [preview](network-ingress.md) needs a port from this list too.

**Port 0 is in every list.** A profile or a request for a task or conversation can't remove it. Some harnesses open a server for themselves that way, and exit if they can't.

### Reserved ports

The guest agent listens on two ports of the guest for the network. No task may connect to them, whatever its list says:

| Port | Use |
| --- | --- |
| 14443 | Target for redirected connections. See [Process identity](process-identity.md) |
| 15001 | Entry to the network for all containers. See [Network egress](network-egress.md) |

The server refuses a list with one of them as an entry, with the error `sandbox-ports-invalid`. A range may include one, and the guest agent cuts it out. Because rules have no addresses, a task can't connect to these ports on the internet either.

**DNS is the exception.** The guest agent answers on port 53, and tasks need it.

### Other port lists

An agent's profile can set `sandbox.ports`, and so can the request that creates a task or conversation. The value of the request replaces the one from the profile.

| Value | Effect |
| --- | --- |
| `common` | The default |
| `{add_connect, add_bind}` | The default with more ports |
| `{connect, bind}` | Lists of your own, which replace the default. One that you leave out stays at the default |
| `all-but-listeners` | Connecting to all ports from 1 to 65535 but the reserved ones. Listening stays at the default |

- A list has single ports and ranges, such as `7000-7010`, with 256 entries at most. UDP follows the list for connecting.
- The rules for port 0 and for the reserved ports apply to every form.
- For one more port, use the form with `add_`. Such a profile also gets later changes of the default.
- A command from `exec` always has `common`, because it has no profile.
- The host sends the list as written. The guest agent expands it and gives the launcher single ports and ranges.

`all-but-listeners` takes about 65,000 rules. From measurements with 56,600 rules, a task should start 55 to 65 milliseconds later with it.

### Kernel settings

The rules only work with these settings of the guest, which come with the [VM image](vm-images.md):

- **`net.ipv4.ip_local_port_range` is `60000 61023`.** The kernel picks ephemeral ports there. Linux's usual range has 28,000 ports, and each one would need a rule. In a test with the usual range, every harness failed to open a server on port 0.
- **The kernel has no support for [`MPTCP`](https://docs.kernel.org/networking/mptcp.html),** which spreads one TCP connection over more than one path. Landlock's TCP rules don't cover it on every version.
- **`dev.tty.legacy_tiocsti` is 0.** Otherwise, a program could type into its own terminal and have the shell behind it run commands.

### Cost

With a list like `common`, about 2,200 rules, Landlock adds about 1.3 milliseconds to the start of a task, and 85 KiB of memory. Each 1,000 port rules add another 0.5 to 1 milliseconds.

## Programs that need changes

afakt's tests ran agents, browsers, package managers, and databases as launches. Most of them ran without changes. These need one:

| Program | Problem | What to do |
| --- | --- | --- |
| Chrome, and tools that start it | Its own sandbox needs a user namespace | Start it with `--no-sandbox`, headless Chrome included. Playwright does that by default, so don't set `chromiumSandbox: true`. Puppeteer needs `args: ['--no-sandbox']` |
| Docker or Podman without root | They need a user namespace and `setuid` helpers | Use the [Docker add-on](add-ons.md) |
| The sandbox of a harness | Sandboxes don't nest | afakt turns it off. The task's own limits replace it |
| `sudo` | It's a `setuid` program | Use [`afakt workload debug`](command-execution.md), or do the work when you build the image |
| `script`, `expect`, `tmux` | They open a terminal | Run them from a main process in `Standard` |
| A server on an unusual port, such as 6006 | The port isn't in the list | Add it to `add_bind` in `sandbox.ports`, and to `add_connect` if another task has to reach it |
| A port that Docker publishes in the guest, such as 9999 | The task can't connect to it, if it isn't in the list | Publish on a port for development, or add it to `add_connect` |

**Without its own sandbox, Chrome doesn't separate web pages from the task.** A page that takes over the browser has the rights of the agent, which include its workspace and its network. The task's limits and the virtual machine still hold.

**afakt doesn't loosen its limits for these programs.** Chrome's sandbox would also need to write to `/proc`. An agent with that right could change the files of other tasks there. Docker without root would need `no_new_privs` off.

## Docker

**A task with access to Docker's socket is root in the guest.** In a test, a launch with the socket did the following:

- It mounted the guest's `/` in a container, and wrote to the guest's `/etc`.
- It started a container with `--network host`, which connected to a reserved port.
- It started a container with `--privileged`, which had every capability.
- Its containers still ran after the launch had ended. In this design, they end with the virtual machine.

The virtual machine is the only limit then.

**Who can use the socket:** every task in a container that has the add-on, commands from `exec` included. From ABI 9 on, that takes Landlock's rule for the socket. On older kernels, Landlock can't control it, and the mount alone decides.

For that reason, a container with the Docker add-on counts as `Privileged` for all rules about who may use it. Its own settings can still be `Strict`, which helps against accidents.

## What it doesn't stop

- **Leftovers in shared folders.** `/tmp` and `/var/tmp` belong to the container, and stay for the [next instance](instances.md#what-survives). A launch can read what an earlier one in the same workload left there. `/dev/shm` starts empty.
- **A main process without Landlock.** In `Standard` and `Privileged`, it isn't limited. If it has the same user as a command, or is root, it can read the command's memory and its input. The other way around, Landlock stops the command.
- **What a command leaves behind.** Its children run until the container ends, with the limits of the command.
- **Connections between tasks.** A task can connect to the server of another task, if the port is in its list.
- **Reading process information.** Tasks of the same user see each other's command lines in `/proc`. Landlock stops them from reading the other's memory and environment.
- **Bugs in the kernel.** Whoever has one controls the guest.
- **Programs that aren't tasks,** such as the ones in containers from Docker.

## When something is wrong

| Situation | Result |
| --- | --- |
| The kernel has no Landlock, or less than ABI 6 | The task doesn't start: `landlock-unavailable`. afakt never runs it without the rules |
| A list has a reserved port, or has more than 256 entries | The server refuses the profile, or the spec of the task or conversation: `sandbox-ports-invalid` |
| A program touches a forbidden file or port | The program gets `Permission denied`, as with file permissions. afakt doesn't get a report |
| `sudo` in a command | `sudo` fails with a message about the `no new privileges` flag |
| The guest's settings differ from the ones that the host sent | The host notices when it compares them, and the create fails (proposed). A hostile guest can lie about that |

## Tests that have to pass

- **Each layer, with a program that attacks it.** It writes outside the allowed folders and connects to a reserved port. It signals another task, reads that task's memory, environment, and terminal, and mounts a file system.
- **A container can't get at afakt's own files.** Root can't move or change `/.afakt`, a link in the place of a writable folder stops the start, and no path leads to the logs of tasks.
- **Every harness** finishes a real task under `common`.
- **Common programs run as launches.** Examples are Chrome, Playwright, Puppeteer, npm, pip, Git over SSH, a development server, PostgreSQL, the debugger of Node.js, and Docker with Compose.
- **Codex with a terminal of its own.** One of its tools has an option for that.
- **The time to start a task** with the narrow rules, the wide rules, and `all-but-listeners`.

Some of this ran with a prototype, on Linux 6.12 with ABI 6 and on a kernel with ABI 11. **These parts are open:**

- The harnesses ran under a list a little shorter than `common`. For listening, only ports 5432 and 9229 had a test of their own.
- Nobody has tried a kernel with ABI 9 or later on macOS.
- The wide rules, `all-but-listeners`, and Landlock together with the capture through `nftables` have no measurement yet.

## In the first iteration

- **There's no Landlock and no system call filter.** containerd's Go client only sets a filter when it's asked to, and afakt doesn't ask.
- **The container has the default 14 capabilities.** Its processes run as user 1000 and have none.
- **`no_new_privs` is on for all processes,** which is the default of containerd. `sudo` doesn't work.
- **Masked paths** are the defaults of containerd.
- **Some of containerd's plugins are off,** which are those for [Kubernetes, image transfer, and the Node Resource Interface](container-init.md#in-the-first-iteration).
- **There's one set of settings,** and no presets.

The [threat model](../../security/threat-model/index.md) and the [assumptions](../../security/assumptions/index.md) say what afakt relies on today.

## Open questions

- **Should commands in `Standard` run outside Landlock?** `sudo apt-get install` in `afakt workload shell` is a natural first step in a development container, and it can't work under Landlock. The recommendation is yes, for workloads without an agent launch. The rule today is that every command has Landlock, and this page describes that.
- **May a task open new terminals?** The recommendation is to keep them forbidden, and to test each harness's own terminal feature with a real model. If one needs it for normal work, all launches should get `/dev/pts`.
- **How do images with tools in other places work?** Under the narrow rules, `/nix`, `/home/linuxbrew`, or `/snap` isn't readable. In a test, an image with Debian's folders and its extra tools in `/opt` worked. The recommendation is a label in the image that names more folders to read. A path in `/.afakt`, `/root`, or `/proc` isn't allowed there.
- **Should each task get its own `TMPDIR`?** The recommendation is to wait until two tasks collide. The launcher would then make a folder in `/tmp` with mode 0700 for each task, and the guest agent would delete it at the end.
