---
type: Architecture
title: Container hardening
description: The limits around programs in a container. Covers namespaces, capabilities, the system call filter, users, and the Landlock rules for files and ports, and the gaps in them.
x-afakt-id: 01mag7azt0f75r6q9fhvsjawvc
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

# Container hardening

Programs in a container can make mistakes, and an agent can run code that someone planted. Container hardening limits what such a program can do to the rest of the guest. That means other tasks, the kernel, and afakt's own programs.

**It isn't the security boundary.** That's the virtual machine. The guest is one trust zone, and no check on the host depends on this page. A program that breaks out of its container controls the guest. It still has no access to the host or to other workloads, and the [network policies](network-policies.md) apply to it as before.

Hardening still helps. It stops accidents, such as an agent that ends the wrong process, and it makes an attack harder.

[Workload model](model.md) defines the other terms.

![What a program does passes one layer after another. The first is the task, with its user, the flag against new privileges, and Landlock. Next is the container, with namespaces, capabilities, the system call filter, and hidden paths. Its root can be read-only. After that comes the virtual machine, which is the security boundary. A connection to the outside also has to pass the network policies on the host.](./container-hardening.d2)

## Layers

| Layer | What it does | Set by |
| --- | --- | --- |
| Namespaces | Hide other containers' processes and files | containerd, for the container |
| Capabilities | Divide up the power of root, and take most of it away | containerd, for the container. `afakt-container-init`, for the task |
| System call filter (seccomp) | Refuses kernel functions that a container doesn't need | containerd, for the container |
| Hidden and read-only paths | Protect kernel settings in `/proc` and `/sys` | containerd, for the container |
| User | Without root, a task can't change files of root | `afakt-container-init`, for the task |
| `no_new_privs` | Makes `sudo` and other `setuid` programs useless for an attack | `afakt-container-init`, for the task |
| Landlock | Limits files, ports, sockets, and signals | `afakt-container-init`, for the task |

Which layers a container has depends on its preset. This page describes the layers, and [Security presets](security-presets.md) lists the settings for `strict`, `standard`, and `privileged`.

**Every launch and every command from `exec` or `shell` runs under Landlock,** in every preset. A main process does so in `strict` only.

### Namespaces

Each container has its own mounts, process IDs, and cgroups. The containers of a workload share the network, the hostname, and shared memory between processes. [Workload model](model.md) says why.

There's no user namespace. Root in a container is root in the guest, with fewer capabilities. User namespaces would also need mapped owners on the workspace and home disks.

### Capabilities

Linux divides the power of root into [capabilities](https://man7.org/linux/man-pages/man7/capabilities.7.html). containerd and Docker both give a container [the same 14](https://github.com/containerd/containerd/blob/fcd43222d6b07379a4be9786bda52438f0dd16a1/pkg/oci/spec.go), and this page calls them the default capabilities:

`AUDIT_WRITE`, `CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `FSETID`, `KILL`, `MKNOD`, `NET_BIND_SERVICE`, `NET_RAW`, `SETFCAP`, `SETGID`, `SETPCAP`, `SETUID`, `SYS_CHROOT`

`afakt-container-init` itself always has at least these. It needs them to change users and to signal tasks. Launches and commands get none, because `afakt-container-init` empties the bounding set first. That includes a launch as root (proposed). It can still use the files that belong to root, as far as Landlock allows.

### System call filter

The filter is the [default profile of containerd](https://github.com/containerd/containerd/tree/fcd43222d6b07379a4be9786bda52438f0dd16a1/contrib/seccomp), without changes. Docker's [default profile](https://docs.docker.com/engine/security/seccomp/) has the same origin. It refuses these, among others:

- **New user namespaces.** They're a common start of attacks on the kernel. Some programs need them for a sandbox of their own, as [Programs that need changes](#programs-that-need-changes) says.
- **`io_uring`.** This interface has a long history of security bugs. Most programs use something else if it's missing.
- **Kernel modules, mounts, and tracing the kernel.**

A spec can't bring its own profile. The choice is between the default and none, and none makes the container `privileged`.

### Hidden paths

The defaults of containerd hide parts of `/proc` and `/sys`, such as `/proc/kcore` and `/sys/firmware`. Others are read-only, such as `/proc/sys`. The guest's kernel settings apply to all containers, and one container can't change them for the others.

### Users

| User | ID | Who runs as it |
| --- | --- | --- |
| The run user | 1000, group 1000 | Launches, commands from `exec` and `shell`, and main processes in `strict` |
| The image's user | From the image | Main processes in `standard` and `privileged` |
| Root | 0 | `afakt-container-init`. A main process or a launch only if its preset or profile allows it |

The workspace and home disks belong to the run user. A main process with another ID can't write to `/workspace`, unless its group can.

## Landlock

[Landlock](https://docs.kernel.org/userspace-api/landlock.html) is a part of the Linux kernel. A process gives it a list of allowed files and ports, and from then on the kernel refuses everything else that Landlock knows. The limits apply to all children too, and no process can remove them.

`afakt-container-init` applies the rules after it has changed the user, right before the program starts. The program replaces the process that applied them, so signals and exit codes work as before.

**These don't run under Landlock:**

- Main processes in `standard` and `privileged`
- afakt's own steps, such as collecting the output. The server refuses to turn Landlock off for anyone else
- [Debug containers](command-execution.md)
- Containers that a task starts through Docker

### Kernel versions

Landlock's version is the number of its Application Binary Interface (ABI), and each kernel has one. afakt restricts every kind of access that the kernel's version knows. Without a rule, such an access fails.

| ABI | What it adds | Without it |
| --- | --- | --- |
| 6 | Limits for signals and abstract sockets. Files and TCP are older | The task doesn't start: `landlock_unavailable` |
| 9 | Connecting to Unix sockets by path | A task can connect to each socket that it can see |
| 10 | User Datagram Protocol (UDP) | A task can send UDP to any port |

afakt's own [guest kernel](vm-images.md) is newer than ABI 10. On Windows, a workload with a GPU uses Microsoft's kernel, which has ABI 7. The last two rows apply there.

### Files

Launches always get the narrow rules. Commands get the narrow rules in `strict`, and the wide ones in `standard` and `privileged`.

**Narrow rules:**

| Right | Paths |
| --- | --- |
| Read and run | `/usr`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/etc`, `/opt`, `/proc`, `/input`, `/context`, and in `/.afakt` the folders `bin`, `harness`, `ca`, and `addons` |
| Read | `/sys/devices/system/cpu` and `/sys/fs/cgroup`. Go and Node.js look there for the number of CPUs |
| Everything | `/workspace`, `/output`, `/tmp`, `/var/tmp`, `/dev/shm`, the folder in `XDG_RUNTIME_DIR`, and the home folder |
| As mounted | Each volume in the container's `mounts`. A read-only volume gives the right to read and run |

**Wide rules** allow reading, writing, and running in every folder at the top of the container, apart from `/.afakt`, `/dev`, `/proc`, and `/sys`. For those four, the narrow rules apply. In `privileged`, `/proc` and `/sys` are open too.

- **Landlock rules only add rights.** A rule for `/` couldn't leave out `/.afakt`. For that reason, `afakt-container-init` lists the folders when a task starts and adds a rule for each. A task can't create another folder at the top.
- **`afakt-container-init` skips a path that doesn't exist** (proposed). Alpine has no `/lib64`, and a sidecar may have no `/workspace`. A missing rule only makes the limits tighter.
- **Landlock comes on top of file permissions.** The run user still can't write to `/etc` in `standard`, because the files there belong to root.
- **The logs of tasks and the control socket** are in `/.afakt/tasks` and `/.afakt/ctl`. No rule allows them, not even for a launch as root.

### Devices and terminals

| Device | Right |
| --- | --- |
| `/dev/null`, `/dev/zero`, `/dev/full` | Read and write |
| `/dev/random`, `/dev/urandom` | Read |
| `/dev/tty`, `/dev/ptmx`, and the task's own terminal | Read, write, and control |
| `/dev/kvm`, `/dev/net/tun`, GPU devices | Only with the [add-on](add-ons.md) that brings them |

**A task can't open a new terminal.** `/dev/pts` has the terminals of all tasks, and they all belong to the run user. A rule for the folder would let one task read and write the terminals of the others. This makes `script`, `expect`, and `tmux` fail in a launch or a command. `afakt workload exec --tty` works, because `afakt-container-init` opens that terminal before it applies the rules.

### Sockets and signals

- **Signals and abstract Unix sockets** only work inside the same task. One launch can't end the process of another.
- **Unix sockets with a path** work inside the same task too. An SSH connection that Git shares between calls is an example. The only other socket is the one of an add-on, such as Docker's. The add-on has a rule for `/var/run/docker.sock` and one for `/run/docker.sock`, because Landlock checks the path behind a link.

### Ports

Landlock knows ports, and no addresses. One rule for a port covers the guest itself and the internet. Which addresses a workload can reach is up to the [network policies](network-policies.md) on the host.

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
| Automatic ports | 60000 to 61023 |

Ports that a container declares in the spec join this list for all launches and commands of the workload (proposed). A sidecar with a message broker on port 5672 works without another setting.

**A server in a task can listen on** the ports for development, databases, caches, and debuggers, and on the automatic ones. It can also ask for port 0, which means that the kernel picks one. For UDP, port 0 is the only choice.

**Port 0 is in every list.** Some harnesses open a server for themselves that way, and exit if they can't.

### Reserved ports

The guest agent listens on three ports of the guest. No task may connect to them, whatever its list says:

| Port | Use |
| --- | --- |
| 14443 | Target for redirected connections. See [Process identity](process-identity.md) |
| 15001 | Entry to the network for all containers. See [Network egress](network-egress.md) |
| 29174 | Mirror for Git |

The server refuses a list with one of them, with the error `sandbox-ports-invalid`. `afakt-container-init` cuts them out of longer ranges. Because rules have no addresses, a task can't connect to these ports on the internet either.

**DNS is the exception.** The guest agent answers on port 53, and tasks need it.

### Other port lists

An agent's profile can set `sandbox.ports`, and so can a request for a launch. The value of the launch replaces the one from the profile.

| Value | Effect |
| --- | --- |
| `common` | The default |
| `{add_connect, add_bind}` | The default with more ports |
| `{connect, bind}` | Lists of your own. One that you leave out stays at the default |
| `all-but-listeners` | Connecting to all ports but the reserved ones. Listening stays at the default |

- A list has single ports and ranges, such as `7000-7010`, with 256 entries at most. UDP follows the list for connecting.
- For one more port, use the form with `add_`. Such a profile also gets later changes of the default.
- A command from `exec` always has `common`, because it has no profile.
- The host sends the list as written, and `afakt-container-init` expands it.

`all-but-listeners` takes about 65,000 rules. From measurements with 56,600 rules, a task should start 55 to 65 milliseconds later with it.

### Kernel settings

The rules only work with these settings of the guest, which come with the [guest image](vm-images.md):

- **`net.ipv4.ip_local_port_range` is `60000 61023`.** The kernel picks automatic ports there. Linux's usual range has 28,000 ports, and each one would need a rule.
- **The kernel has no support for [`MPTCP`](https://docs.kernel.org/networking/mptcp.html),** which spreads one TCP connection over more than one path. Landlock's TCP rules don't cover it on every version.
- **`dev.tty.legacy_tiocsti` is 0.** Otherwise, a program could type into its own terminal and have the shell behind it run commands.

### Cost

With `common`, Landlock adds about 1.3 milliseconds to the start of a task, and 85 KiB of memory. Each 1,000 port rules add another 0.5 to 1 milliseconds.

## Programs that need changes

afakt's tests ran agents, browsers, package managers, and databases as launches. Most of them ran without changes. These need one:

| Program | Problem | What to do |
| --- | --- | --- |
| Chrome, and tools that start it | Its own sandbox needs a user namespace | Start it with `--no-sandbox`. Playwright does that by default. Puppeteer needs `args: ['--no-sandbox']` |
| Docker or Podman without root | They need a user namespace and `setuid` helpers | Use the [Docker add-on](add-ons.md) |
| The sandbox of a harness | Sandboxes don't nest | afakt turns it off. The task's own limits replace it |
| `sudo` | It's a `setuid` program | Use [`afakt workload debug`](command-execution.md), or do the work when you build the image |
| `script`, `expect`, `tmux` | They open a terminal | Run them from a main process in `standard` |
| A server on an unusual port, such as 6006 | The port isn't in the list | Add it in `sandbox.ports` |

**Without its own sandbox, Chrome doesn't separate web pages from the task.** A page that takes over the browser has the rights of the launch, which include its workspace and its network. The task's limits and the virtual machine still hold.

## Docker

**A task with access to Docker's socket is root in the guest.** It can start a container that has all the guest's files and no Landlock rules. In a test, such a container also connected to a reserved port. The virtual machine is the only limit then.

For that reason, a container with the Docker add-on counts as `privileged` for all rules about who may use it. Its own settings can still be `strict`, which helps against accidents.

## What it doesn't stop

- **Leftovers in shared folders.** `/tmp`, `/var/tmp`, and `/dev/shm` belong to the container. A launch can read what an earlier one left there.
- **Connections between tasks.** A task can connect to the server of another task, if the port is in its list.
- **Reading process information.** Tasks of the same user see each other's command lines in `/proc`. Landlock stops them from reading the other's memory.
- **Bugs in the kernel.** Whoever has one controls the guest.
- **Programs that aren't tasks,** such as the ones in containers from Docker.

## When something is wrong

| Situation | Result |
| --- | --- |
| The kernel has no Landlock, or less than ABI 6 | The task doesn't start: `landlock_unavailable`. afakt never runs it without the rules |
| A list has a reserved port, or has more than 256 entries | The server refuses the profile or the launch: `sandbox-ports-invalid` |
| A program touches a forbidden file or port | The program gets `Permission denied`, as with file permissions. afakt doesn't get a report |
| `sudo` in a command | `sudo` fails with a message about the `no new privileges` flag |
| The guest's settings differ from the ones that the host sent | The host notices when it compares them, and the create fails (proposed). A hostile guest can lie about that |

## In the first iteration

| Topic | Now |
| --- | --- |
| Landlock | None |
| System call filter | None. `ctr run` only sets one with `--seccomp`, and afakt doesn't pass that |
| Capabilities | The default 14 for the container. Its processes run as user 1000 and have none |
| `no_new_privs` | On for all processes. That's the default of containerd. `sudo` doesn't work |
| Hidden paths | The defaults of containerd |
| Presets | None. There's one set of settings |

The [threat model](../../security/threat-model/index.md) and the [assumptions](../../security/assumptions/index.md) say what afakt relies on today.

## Open questions

- **Should commands in `standard` run outside Landlock?** `sudo apt-get install` in `afakt workload shell` is a natural first step in a development container, and it can't work under Landlock. The recommendation is yes, for workloads without an agent launch. The rule today is that every command has Landlock, and this page describes that.
- **May a task open new terminals?** The recommendation is to keep them forbidden, and to test each harness's own terminal feature with a real model. If one needs it for normal work, all launches should get `/dev/pts`.
- **How do images with tools in other places work?** Under the narrow rules, `/nix` or `/home/linuxbrew` isn't readable. The recommendation is a label in the image that names more folders to read. A path in `/.afakt`, `/root`, or `/proc` isn't allowed there.
- **Should each task get its own `TMPDIR`?** The recommendation is to wait until two tasks collide.
