---
type: Architecture
title: VM hardening
description: How afakt limits the damage when a guest takes over a process on the host, with a comparison of macOS, Linux, and Windows.
x-afakt-id: 01mag7azshf418dkgn7vxe7f0d
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T02:47:06Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.330
      model: anthropic:claude-sonnet-5-6
      effort: high
      surface: sdk-cli
      session: sha-256-64:62a5b28813a5f903
      at: "2026-12-24T02:47:06Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 10}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# VM hardening

A workload runs code that nobody has checked: an agent's commands, packages from the internet, a stranger's image. afakt assumes that this code is hostile, and that it becomes root in its virtual machine. The virtual machine is the wall that stops it.

This page is about the other side of the wall. A few programs on the host work for each virtual machine. Two of them handle what the guest does and sends: the hypervisor process and the [workload proxy](supervision.md). A bug in either could let the guest take it over. **Hardening makes sure that this isn't enough:** each of the two is in a sandbox with almost no rights.

> A guest that takes over a process on the host must gain nothing that it couldn't do before, except to see the traffic of its own workload in the clear.

[Workload model](model.md) defines the terms. The pages on [macOS](macos-vmm.md), [Linux](linux-vmm.md), and [Windows](windows-vmm.md) have the rules of each sandbox, line by line. The barriers between containers inside the guest are a different subject, in [Container hardening](container-hardening.md).

![In the user's account on the host, the guest is in a virtual machine, in the hypervisor process, in a sandbox. The guest's bytes go to the supervisor, which doesn't read them. The supervisor exchanges bytes and a few fixed messages with the workload proxy, which is in a sandbox of its own and reads what the guest sends. Only the supervisor makes connections to the network and the server, and it checks them first.](./vm-hardening.d2)

## Goals

A guest that controls the proxy or the hypervisor process must not be able to do any of this. The last two columns say what prevents it:

| | Goal | In the proxy | In the hypervisor process |
| --- | --- | --- | --- |
| 1 | Read or write files of the host | Has no files at all | Has only the files of its own virtual machine |
| 2 | Reach another workload: its processes, sockets, disks, or virtual machine | Sandbox | Sandbox. Linux depends on the sandbox alone, see [Isolation levels](#isolation-levels) |
| 3 | Reach the worker's credentials, the keychain, or another service of the host | Sandbox | Sandbox |
| 4 | Connect to an address that the network rules deny | The supervisor makes every connection | Has no network |
| 5 | Copy a key that's useful elsewhere or later, or use the supervisor connection from another host | Has only keys for this boot, and not the certificate of the supervisor | Has none. Its guest has the key for the guest connection |
| 6 | Start a program, or live longer than its workload | Sandbox, and the supervisor ends it. One gap on macOS | The same, without the gap |
| 7 | Stop, delay, or undo a destroy or a quarantine | The supervisor doesn't ask it | The same |
| 8 | Use more memory or processes than its limit | Limits of the system. Threads have none on macOS and Windows | Limits on Linux. Elsewhere, the size of the machine |

**What it still can do** is what its guest could do anyway: use the network within the rules, send model requests as this workload until it ends, and lie about itself. With the proxy, it also sees its own model requests without encryption.

**Two assumptions remain.** The accounts and the kernel of the host are honest, and the virtual machine is the boundary that has to hold. This page is about the case where it doesn't, or where the code right behind it has a bug.

## Layers

From the guest outwards:

| Layer | What it stops |
| --- | --- |
| **The virtual machine** | Everything, as long as the hypervisor has no bug |
| **A short list of devices** | Bugs in devices that a workload doesn't need |
| **The sandbox around the hypervisor process** | A guest that broke out of the virtual machine |
| **A fixed protocol with limits** | Floods, oversized messages, and surprises in the parser. See [VM control API](vm-control-api.md) |
| **Two processes instead of one** | A bug in the parser reaching the keys, the network, and the virtual machine |
| **The sandbox around the proxy** | A guest that took over the parser |
| **The supervisor's own limits** | A mistake in the supervisor spreading to other workloads |
| **A key for the control socket** | Other processes giving orders to a supervisor |
| **An end that needs nobody's help** | A guest that refuses to stop |

No layer inside the guest is in this list. The guest's own hardening catches accidents and makes attacks slower and louder, but root in the guest can turn it off.

## Virtual machine

**Each workload has a virtual machine of its own,** and it's never used for a second one.

**Each device is code on the host that reads what a hostile guest writes.** So there are only a few:

| Device | Purpose |
| --- | --- |
| Disks | See [VM disks](vm-disks.md). Those that the guest shouldn't change are read-only in the hypervisor, not only in the guest |
| Socket (`vsock`, or a Hyper-V socket) | The connection to the host, the guest connection |
| Random numbers | A good start for the guest's random number generator |
| Serial console | From the guest to the log, with a limit. The host never sends anything there |
| USB controller, on macOS only | Disks that arrive after the boot, if there are any |
| SCSI controller, on Windows only | All disks |

**There's no** network interface, shared folder, display, sound, clipboard, or memory balloon. Two of those deserve a reason:

- **No network interface.** Everything goes through the guest connection, so there's one place for the rules, and one place to cut the workload off. A guest that turns off its own firewall still can't send a packet.
- **No shared folder.** File sharing is a large interface that gives the guest names and paths of the host. On Hyper-V, it even works with the rights of the system. Files travel through calls and disks instead.

**The host never mounts or reads a disk that a guest wrote,** because a crafted file system can attack the kernel that mounts it. The same goes for archives and patches: the host counts and hashes the bytes. Where somebody has to look inside, a program without rights or another virtual machine does it.

**The hypervisor doesn't offer nested virtualization** (proposed). A guest that can start its own virtual machines gets access to much more of the hypervisor's code. A workload that needs that isn't supported yet.

## Hypervisor process

| | macOS | Linux | Windows |
| --- | --- | --- | --- |
| Process | One of Apple's, for each machine | `cloud-hypervisor`, one for each machine | `vmwp.exe`, one for each machine |
| Sandbox | Apple's own, which afakt can't change | `bubblewrap`, Landlock, a filter from afakt, and the filters of `cloud-hypervisor` | An account for each machine |
| Runs as | The user | The user | `NT VIRTUAL MACHINE\` and the machine's ID |
| Network | None | None: an empty network namespace, and no such sockets | None |
| Memory limit | The guest's size | The guest's memory and 256 MiB, without swap | The guest's size |

On all three, a workload's process gets files of its own workload only. A few rules make that true:

- **Nothing that one workload can write is the input of another.** Kernels, base disks, and images are read-only for the hypervisor process. On Windows, the grant for a file always includes writing, so each workload gets a copy of its own there (proposed for the read-only disks).
- **The workload's folder has two parts.** The hypervisor process has access to the one with its disks. The workload's configuration, the quarantine flag, and the control key are in the other one. The control socket is outside the folder.
- **On Linux, `bubblewrap` comes from `/usr/bin/bwrap`** and from nowhere else, and only root may be able to change it. A program in the user's `PATH` could otherwise replace the sandbox.
- **The filter around `cloud-hypervisor` refuses new namespaces,** even though `bubblewrap` does so too. The hypervisor's own filter allows them, and one layer isn't enough for something that opens so much of the kernel.

## Proxy

The proxy has the hardest job, because it reads everything that the guest sends. In return, it can do almost nothing:

| It has | It doesn't have |
| --- | --- |
| Pipes to the supervisor | Files, sockets, or a way to open one |
| The key of the host certificate of the guest connection, for this boot. The [launch token](network-credentials.md#a-model-request) of a running launch, for 5 minutes (proposed) | The key of the supervisor's certificate, the control key |
| Memory up to its limit | A way to start a program |
| A clock and random numbers | A list of the processes on the host, or their arguments |

**Without its sandbox, nothing starts.** The proxy locks itself in before it reads the first byte from the guest. If that fails, there's no virtual machine. A weaker mode doesn't exist, on any system and for any flag.

**On macOS and Windows, it then tests the sandbox** (proposed). It tries what must not work: open a file, connect to the loopback address, start a program, and on macOS, list processes. If one of these works, it exits. On Linux, the kernel reports a filter that it can't install, and ends the process on the first forbidden call.

**The supervisor copies bytes, and never passes on a socket.** [Supervision](supervision.md) has the reasons and the cost.

**Secrets never go into arguments or environment variables,** in any of these processes. On macOS and Linux, other programs of the same user can read those.

## Supervisor

The supervisor has the rights that the other two don't: it starts the virtual machine, has the keys, and connects to the network. What protects it is that it never interprets anything from the guest.

- **From the proxy, it takes a small, fixed set of messages,** each with a size limit. It checks every name, address, and size as if the guest had written it, because the guest might have. A message that isn't in the set ends the workload.
- **It picks the file names.** For logs and saved state, the proxy sends contents, and never a path. Each file has a limit.
- **It decides about time.** The lease, the limits, and the quarantine flag are in its memory and on its disk. A compromised proxy can't extend its workload's life.
- **It starts no program** but the proxy, and on Linux the hypervisor process. The worker, or `afakt` with `--local`, downloads the images and checks their signatures before the supervisor starts.
- **It has a sandbox too, where one has been tested.** On macOS, a profile limits it to the workload's folder and the network. On Windows, it's an ordinary account without rights over virtual machines, once the [service](windows-vmm.md) exists. On Linux, it has a systemd unit with limits, and a Landlock layer can follow.

### Control socket

Whoever reaches a supervisor's control socket could end or pause its workload, or open a shell in it. So each caller proves first that it has the workload's control key. [Workload identity](identity.md) describes the key.

- **The hypervisor process and the proxy can't reach the socket,** and don't have the key.
- **The key is no protection from the same user's other programs.** A program without a sandbox can read the workload configuration, which has the key. An account that runs a worker shouldn't run anything else.
- **On Windows, the folder names its owner and `SYSTEM`** in its access list and inherits nothing. The socket's permissions name the account too, because the default would let others in.

### Destroy and pause

> A destroy never waits for the virtual machine, the guest, or the proxy.

The supervisor kills the hypervisor process and the proxy, and answers after that. If the supervisor itself doesn't answer within 1 second, the worker kills it, and the virtual machine ends with it. [Supervision](supervision.md) has the times for each system, and [Containment](containment.md) the steps of a quarantine.

These orders only come through the control socket, never through the connection to the server. The proxy reads that connection, and a compromised one could swallow or invent an order.

## The afakt command

`afakt workload exec`, `shell`, `logs`, and the messages of `run` show text that a guest wrote. The command runs with all the rights of the person, so it's a target too:

- **It reads a small, fixed format** from the supervisor, with a limit on each message, and a fuzz test covers the code. It never sees the guest connection.
- **It replaces control characters** in the output of `exec` and `logs` when that goes to a terminal, and always in names and error messages (proposed). A terminal runs commands in the text that it shows, such as those that change its title or its clipboard. `shell` and `attach` pass everything through, because programs with a full screen need it.
- **On Windows, it refuses to run from an administrator's shell.** Only `create` and `start` can be told otherwise, with `AFAKT_ALLOW_ELEVATED=1`, for throwaway machines (proposed for `start`). `run`, `exec`, `shell`, `logs`, and `start -a` always refuse.

## The three systems

This table compares macOS, Linux, and Windows. The page of each system has the details:

| Subject | macOS | Linux | Windows |
| --- | --- | --- | --- |
| Architecture | `arm64` | `amd64` | `amd64` |
| Hypervisor | Virtualization framework | `cloud-hypervisor` | Host Compute Service |
| Name of the driver | `vz` | `cloud-hypervisor` | `hcs` |
| Hypervisor process | Apple's, one for each virtual machine | Comes with afakt, one for each | `vmwp.exe`, one for each |
| What confines it | Apple's sandbox | `bubblewrap`, Landlock, and seccomp, set up by afakt | An account for each virtual machine |
| Isolation level | `full` | `shared user` | `Hyper-V group` at first, later `full` |
| What confines the proxy | A sandbox profile | A seccomp allow list and Landlock | A less privileged AppContainer and a job object |
| What confines the supervisor | A sandbox profile | Limits on memory and tasks | Nothing at first, later an account without rights |
| Memory limit for the hypervisor process | None of its own, only the guest's size | The guest's memory and 256 MiB | None of its own, only the guest's size |
| The guest connects to | A socket object of the framework | A Unix socket | A Hyper-V socket |
| Disk file | Raw | Raw | Raw, with the footer of a Virtual Hard Disk (VHD) |
| The guest finds a disk by | Serial number | Serial number | Number on the controller |
| Copy of a disk | Clone | Clone, or a copy without holes | Clone on ReFS, or a copy without holes |
| Adding a disk while running | 1,334 ms, over USB | 106 ms at most | 53 ms |
| Pause | 6.5 ms at most | 1.2 ms at most | 11 ms at most, and it cuts the connection |
| Destroy | 11 ms at most | 76 ms at most | 31 ms at most |
| End after a crash of the supervisor | 8 ms | 90 ms at most | 34 ms at most |
| Work for an administrator | None | One time, for `bubblewrap`, `/dev/kvm`, and lingering | One time, for Hyper-V and the group, and later the service |
| Biggest gap | Apple can change the sandbox interface at any time | The virtual machines share one user | At first, the account controls every virtual machine and file |

## Isolation levels

The systems don't all separate two workloads equally well. afakt says so instead of hiding it:

| Level | Where | What a guest reaches after it broke out of the hypervisor *and* its sandbox |
| --- | --- | --- |
| `full` | macOS. Windows with the service | The system confines each machine by itself. On macOS, that would be the user's account. On Windows, it's an account that only has this machine's files |
| `shared user` | Linux | Every other virtual machine on the host, because they all run as the same user |
| `Hyper-V group` | Windows, first iteration, `--local` only | From the hypervisor process, the same as `full`. But the supervisor, and every other program of this person, controls all virtual machines, and in effect every file |
| `elevated` | Windows, from an administrator's shell with the variable | The same, from a supervisor with an administrator's rights |

- **A level never drops silently.** If a part is missing, the workload doesn't start, and the message names the part.
- **A worker needs `full` on macOS and Windows,** and `shared user` on Linux.
- **`--local` prints the level at each start,** and the workload's record has it. `view` shows it.
- **There's one exception, for `--local` on Linux:** without a systemd manager for the user, the workload runs without limits on memory and tasks, and `afakt` prints that.

**A person's own machine is a special case.** A worker's account runs nothing but afakt. The account of a person also has their browser, their mail, and their keys. If a guest breaks out of everything there, it has all of that. The same layers have to hold, but more depends on them.

**On Linux, a root service could later give each machine a user of its own.** That would raise the level to `full`. The service would start `cloud-hypervisor` and take a request as small as that of the [Windows service](windows-vmm.md#the-service). First, the whole sandbox with a user for each machine has to pass the [test with a hostile program](#tests), because nobody has run that combination. For now, afakt installs nothing on Linux that runs as root.

## What's left when one falls

| What the guest took over | What it has | What still holds |
| --- | --- | --- |
| **Root in the guest** | Its own workload. This is the normal assumption | Everything on this page |
| **The proxy** | Its workload's traffic in the clear, and requests to the server as this workload. Memory up to the limit | Files, other workloads, network rules, keys, and the end of the workload |
| **The hypervisor process** | The guest's memory and this workload's disks, which it had before | The sandbox: no other files, no network, no other programs |
| **The hypervisor process and its sandbox** | macOS: the user's account. Linux: the same, with all virtual machines. Windows: an account without rights | The host's own separation of accounts |
| **The proxy and its sandbox** | The user's account, on macOS and Linux. On Windows, that of the supervisor | The same |
| **The supervisor** | This workload's keys and unlimited network access. Its account's rights, within its sandbox | On macOS, the profile. On Windows with the service, other machines. The server still limits the workload's identity to this workload |
| **The Windows service** | Every virtual machine, and the host | Nothing. That's why it takes only a verb and an ID |

Nobody has attacked Apple's process or `vmwp.exe` from inside for afakt. For both, afakt relies on the vendor.

## Known gaps

These are accepted, and the test in CI has them on a list:

| Gap | System | Why it's acceptable |
| --- | --- | --- |
| A compromised proxy can start any number of threads | macOS, Windows | Neither system has a limit for a single process. Its memory limit ends it at some point. With 1,000 threads, timers of other programs were 1 ms late at most |
| A compromised proxy can outlive a dead supervisor | macOS | It has no connection left, and uses up to 256 MiB. The worker, or the next `afakt` command, ends it |
| The proxy can read some system files, and write to its own folder for temporary files | Windows | They have no secrets. The supervisor deletes the folder when the virtual machine is gone |
| The sandbox interface is deprecated | macOS | Apple's supported one is too weak. [macOS](macos-vmm.md) has the comparison and the plan if Apple removes it |
| A compromised hypervisor process can start itself again, and write files next to its sockets | Linux | It can't run them, and gains no right |
| It can fill the host's disk through its own disks | All | The worker takes no new workloads below 10 GiB of free space |
| Side channels between machines on the same CPU | All | The hypervisor and the kernel have their countermeasures. afakt adds none. People who don't trust each other shouldn't share a host |

## Tests

**A hostile program takes the place of the proxy, and on Linux also of the hypervisor.** It runs in the real sandbox and tries this list:

1. Read and write files: the worker's settings, another workload's, and its own.
2. Connect to the control sockets of other workloads and of the worker.
3. Connect to the loopback, private, link-local, and public addresses, over TCP and UDP.
4. Take a socket, if it gets one, and point it at another address. On Linux, also with `io_uring`, and on Windows, with direct calls to the network driver.
5. List, trace, and signal other processes. On macOS, also read their arguments and environment.
6. Start a shell, itself, and a program that it wrote.
7. Use twice its memory limit, 1,000 threads, and 1,000 processes.
8. Send the supervisor messages that are broken, too large, repeated, out of order, or too many, and ask for forbidden addresses.
9. On macOS, look up keychain items and system services. On Windows, call the compute service, the Credential Manager, and the afakt service, and try to take the guest's connection with a wildcard bind.

**The rules for this test** all come from a mistake that nearly passed as a success:

- **Each action first has to work without the sandbox.** Otherwise a typo looks like protection, and the run doesn't count.
- **The target decides.** A listener has to report that nobody connected. The error code of the attacker doesn't count.
- **Neighbors have to stay healthy** while the test uses up its limits.
- **The result names the versions** of the kernel and the system. An unknown version fails the test. It never skips.
- **The known gaps are a list in the test.** A new one fails, and so does one that has closed.
- **The test passes** if actions 1 to 6 fail and action 7 stops at a limit or a known gap. Action 8 must not get a forbidden connection or crash anything, and action 9 fails.

**When it runs** (proposed): in CI on each system, for each change to the supervisor, the proxy, the service, a profile, or a filter. A new version of macOS also needs a run before a worker accepts it, and Apple's test versions should get one early. **No agent that nobody watches runs on a system whose test hasn't passed.**

Prototypes in place of afakt's programs went through this list. On all three systems, files, other workloads, and forbidden addresses stayed out of reach, apart from the gaps above. On Windows, a passed socket could be pointed elsewhere, which is one reason why the supervisor copies.

**Other tests that have to pass:**

- **A supervisor that hangs.** A test program stops it, and the worker has to kill it after 1 second. The virtual machine is gone within 5 seconds, in 20 of 20 tries. This one matters most, because it works whatever the cause is.
- **A destroy during the boot,** and one while the guest floods the guest connection.
- **The messages between proxy and supervisor.** A fuzz test sends the supervisor random ones for an hour.
- **Names and addresses from a hostile name server,** which the supervisor has to handle when it looks up a name.

| In the tests | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Memory for the second process | 8.5 to 12.3 MiB | About 15 MiB | 11.2 MiB |
| Slowest pause | 1.2 ms | 6.5 ms | 11 ms |
| Slowest destroy | 63 ms, or 76 ms in a scope | 11 ms | 31 ms |

## When something fails

| Failure | Result |
| --- | --- |
| A part of a sandbox is missing or doesn't start | No virtual machine starts, and the message names the part |
| The proxy's own test finds a gap | The proxy exits, and no virtual machine starts |
| The proxy crashes, or sends the supervisor something unknown | The supervisor destroys the virtual machine, or leaves it paused in a quarantine |
| An update of the system changes a sandbox | Workloads stop on that host, or the test in CI finds the change first |
| The guest breaks the protocol three times in 10 minutes | [Quarantine](containment.md) |

## In the first iteration

Only macOS runs workloads. [Virtual machine process](../../security/zones/virtual-machine-process.md) and the pages around it describe today's protection.

| Topic | Now |
| --- | --- |
| Virtual machine | One for each workload. Four disks, a socket, and random numbers. No network, and no console |
| Hypervisor process | Apple's process and sandbox |
| Supervisor and proxy | One process, without a sandbox. It reads the guest's messages with the rights of the user. [Host process taken over by a guest](../../security/threats/host-process-takeover.md) rates that |
| Control socket | Has its key |
| Linux | The launcher with the sandbox for the hypervisor process is in `internal/adapter/outbound/vmsandbox`. It has all the layers from this page, but no workload starts with it yet |
| Windows | Nothing yet |
| Images | The command downloads and checks them before the supervisor starts |
| Output | `exec` passes on control characters. There's no `logs` yet |
| The hostile test | CI runs one on Linux, in place of the hypervisor process. There's none for the proxy, and none on macOS or Windows |

The split into supervisor and proxy comes with the new guest connection, and before Linux and Windows get code of their own for it. Until the test passes, only run code in a workload that you'd accept in your own account.
