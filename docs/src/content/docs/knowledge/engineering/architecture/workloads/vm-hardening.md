---
type: Architecture
title: VM hardening
description: How afakt limits the damage when a guest takes over a process on the host, with a comparison of macOS, Linux, and Windows.
x-afakt-id: 01mag7azshf418dkgn7vxe7f0d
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
sidebar: {order: 10}
x-afakt-relations:
  describes:
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/control-sequences.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/weaker-isolation-stated.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/shell-command/shell-control-sequences.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/text-in-messages.yaml
    - ../../../../../../requirements/disks-not-mounted.yaml
    - ../../../../../../requirements/supervisor/confined-reader.yaml
    - ../../../../../../requirements/supervisor/no-computer-files.yaml
    - ../../../../../../requirements/supervisor/own-machine.yaml
    - ../../../../../../constraints/windows-vm-file-access.yaml
    - ../../security/controls/one-machine-per-workload.md
    - ../../security/controls/short-device-list.md
    - ../../security/controls/stop-without-the-guest.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# VM hardening

A workload runs unchecked code. Examples include a stranger's image and packages from the internet, along with an agent's commands. afakt assumes this code is hostile and becomes root in its virtual machine. Confinement comes from the virtual machine.

Here is the host's side of that boundary. For each virtual machine, a small number of programs run on the host. Among them, the hypervisor process and the [workload proxy](supervision.md) handle what the guest does and sends. A bug in either could let the guest take it over. **Hardening limits what that gets the guest:** each of the two is in a sandbox.

> A guest that takes over the hypervisor process must gain nothing that it couldn't do before. One that takes over the proxy gets the network and the credentials of its own workload, and neither a file of the host nor a way to start a program.

The proxy reads hostile data and is still on the trusted side. Its work needs the network and the credentials. **Its sandbox comes in a [later step](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps) than the proxy.** Until then, a guest that takes over its proxy has the rights of the user's account.

[Workload model](model.md) defines the terms. The pages on [macOS](macos-vmm.md), [Linux](linux-vmm.md), and [Windows](windows-vmm.md) have the rules of each sandbox, line by line. The barriers between containers inside the guest are a different subject, in [Container hardening](container-hardening.md).

![In the user's account on the host, the guest is in a virtual machine, in the hypervisor process, in a sandbox. The supervisor accepts the guest's connection and passes it on unread to the workload proxy, which is in a sandbox of its own and reads what the guest sends. From there, connections go to the Internet and to the server. Apart from the guest's traffic, the supervisor has its own connection to the server, and exchanges a small number of fixed messages with the proxy.](./vm-hardening.d2)

## Goals

Neither process may give a guest that controls it any of these abilities, apart from the network in the proxy. What prevents each action is in the two columns on the right:

| | Goal | In the proxy | In the hypervisor process |
| --- | --- | --- | --- |
| 1 | Read or write files of the host | Has no files at all, apart from [what Windows lets it read](#known-gaps) | Has only the files of its own virtual machine |
| 2 | Reach another workload: its processes, sockets, disks, or virtual machine | Sandbox | Sandbox. Linux depends on the sandbox alone, see [Isolation levels](#isolation-levels) |
| 3 | Reach the worker's credentials, the keychain, or another service of the host | Sandbox | Sandbox |
| 4 | Connect to an address that the network rules deny | Nothing. The proxy applies the rules and connects by itself | Has no network |
| 5 | Copy a key of afakt that's useful elsewhere or later, or use the supervisor's connection to the server | Has only keys and tokens of its own instance, not the supervisor's. A long-lived token of an entry [is the exception](../../../rfcs/0019-workload-trust-boundary/threat-model.md#accepted-risks) | Has none. Its guest has the key for the guest-proxy connection |
| 6 | Start a program, or live longer than its workload | Sandbox, and the supervisor ends it. One gap on macOS | The same, without the gap |
| 7 | Stop, delay, or undo a destroy or a quarantine | The supervisor doesn't ask it | The same |
| 8 | Use more memory or processes than its limit | Limits of the system. Threads have none on macOS and Windows | Limits on Linux. Elsewhere, the size of the machine |

**Once a guest takes over the proxy, it can do [more than before](../../../rfcs/0019-workload-trust-boundary/threat-model.md#a-compromised-proxy).** With the network rules out of the way, such a guest can connect to the private network, and on Linux to services on the same host. On Windows, it gets to them [through a passed socket](../../../rfcs/0019-workload-trust-boundary/processes.md#the-sandbox-on-each-system). The profile on macOS refuses them. The guest also gets the values of the workload's credentials and the traffic in the clear. Model requests and signatures go out as this workload, and the attacker has a say in what gets into the audit log from then on. A hypervisor process that's taken over keeps only the abilities of its guest.

**The design assumes that the host's accounts and kernel are trustworthy.** It also assumes that [a guest hasn't compromised the supervisor or the proxy](../../../rfcs/0019-workload-trust-boundary/threat-model.md#a-new-assumption). Everything depends on the virtual machine as the security boundary, and whatever runs in that machine counts as hostile. This page covers a breach of that boundary or a bug in the code right behind it.

## Layers

From the guest outwards:

| Layer | What it stops |
| --- | --- |
| **The virtual machine** | Everything, as long as the hypervisor has no bug |
| **A short list of devices** | Bugs in devices that a workload doesn't need |
| **The sandbox around the hypervisor process** | A guest that broke out of the virtual machine |
| **A fixed protocol with limits** | Floods, oversize messages, and surprises in the parser. See [VM control API](vm-control-api.md) |
| **Split between supervisor and parser** | A bug in the parser gaining access to the supervisor's keys or to the virtual machine itself, and a crash or a flood that delays the end |
| **The sandbox around the proxy** | A guest that took over the parser getting to files or starting programs |
| **The supervisor's own limits** | A mistake in the supervisor spreading to other workloads |
| **A key for the control socket** | Other processes giving orders to a supervisor |
| **An end that needs nobody's help** | A guest that refuses to stop |

No layer inside the guest is in this list. The guest's own hardening catches accidents and makes attacks slower and louder, but root in the guest can turn it off.

## Virtual machine

**Each workload has a virtual machine of its own,** and it's never used for a second one.

**Each device is code on the host that reads what a hostile guest writes.** For that reason, afakt offers only a small set:

| Device | Purpose |
| --- | --- |
| Disks | See [VM disks](vm-disks.md). Those that the guest shouldn't change are read-only in the hypervisor, not only in the guest |
| Socket (`vsock`, or a Hyper-V socket) | The connection to the host, the guest-proxy connection |
| Random numbers | A good start for the guest's random number generator |
| Serial console | From the guest to the log, with a limit. The host never sends anything there |
| USB controller, on macOS only | Disks that arrive after the boot, if there are any |
| SCSI controller, on Windows only | All disks |

**There's no** network interface, shared folder, display, sound, clipboard, or memory balloon. The reasons for excluding the network interface and shared folder are below:

- **No network interface.** Everything goes through the guest-proxy connection, so there's one place for the rules, and one place to cut the workload off. A guest that turns off its own firewall still can't send a packet.
- **No shared folder.** File sharing is a large interface that gives the guest names and paths of the host. On Hyper-V, it even works with the rights of the system. Files travel through calls and disks instead.

**The host never mounts a disk that a guest wrote, or reads the file system on it,** because a crafted file system can attack the kernel that mounts it. Archives and patches work the same way: the host counts and hashes the bytes. Where somebody has to look inside, a program without rights or another virtual machine does it.

**On Windows, the worker reads the workspace disk as bytes after the virtual machine ended,** to [release its zero ranges](windows-vmm.md#disks). It reads the raw disk in blocks and only compares them with zero. That comparison picks the ranges to release. Apart from that, the guest's bytes don't change an offset, a length, a path, or another branch. afakt doesn't read any field of the guest's file system. Before a later boot, the supervisor copies a released disk to a `.plain` file next to it, which has the same rights. It removes that file when the copy fails, and at the next start.

**The hypervisor doesn't offer nested virtualization** (proposed). A guest that can start its own virtual machines gets access to much more of the hypervisor's code. A workload that needs that isn't supported yet.

## Hypervisor process

| | macOS | Linux | Windows |
| --- | --- | --- | --- |
| Process | One of Apple's, for each machine | `cloud-hypervisor`, one for each machine | `vmwp.exe`, one for each machine |
| Sandbox | Apple's own, which afakt can't change | `bubblewrap`, Landlock, a filter from afakt, and the filters of `cloud-hypervisor` | An account for each machine |
| Runs as | The user | The user | `NT VIRTUAL MACHINE\` and the machine's ID |
| Network | None | None: an empty network namespace, and no such sockets | None |
| Memory limit | The guest's size | The guest's memory and 256 MiB, without swap | The guest's size |

On all three, a workload's process gets files of its own workload only. These rules make that true:

- **Nothing that one workload can write is the input of another.** Kernels, base disks, and images are read-only for the hypervisor process. On Windows, the grant for a file always includes writing. To prevent sharing a writable file, each workload gets its own copy there (proposed for the read-only disks).
- **The workload's folder has two parts.** The hypervisor process has access to the one with its disks. The workload's configuration, the quarantine flag, and the control key are in the other one. The control socket is outside the folder.
- **On Linux, `bubblewrap` comes from `/usr/bin/bwrap`** and from nowhere else. A program in the user's `PATH` could otherwise replace the sandbox.
- **The filter around `cloud-hypervisor` refuses new namespaces,** even though `bubblewrap` does so too. The hypervisor's own filter allows them, and one layer isn't enough for something that opens so much of the kernel.

## Proxy

The proxy has the hardest job, because it reads everything that the guest sends. It also connects to sites and adds credentials. In its sandbox, it can do little besides that:

| It has | It doesn't have |
| --- | --- |
| The pipe to the supervisor and the sockets from it. A network | Files, or a way to open one. Unix sockets of its own, and a listener |
| The keys and tokens of its instance that it uses, and the values of the workload's credentials, only in memory | The supervisor's keys and tokens, and the control key |
| Memory up to its limit | A way to start a program |
| A clock and random numbers | A list of the processes on the host, or their arguments |

**A listener stays out on Linux only because of what the filter lacks.** It has `connect`, and neither `sendto` nor `sendmsg`. With them, a hostile program in a [trial](../../../rfcs/0019-workload-trust-boundary/processes.md#trials-of-this-design) got a UDP listener in the full sandbox.

**In trials, the proxy had a little more than the table says:**

| System | Also there |
| --- | --- |
| Linux | `/dev/null` as input and output, a pipe to the supervisor for the text of a crash, and what Go's runtime needs for waiting. It gets one variable, `GODEBUG=containermaxprocs=0,updatemaxprocs=0`. Without it, Go keeps a file of the cgroup open |
| macOS | One descriptor of the type `NPOLICY`, whose source the trial didn't find, and a socket for each `exec` that runs |
| Windows | The proxy can read some files and registry keys of the system, and write to its AppContainer's own folder for temporary files. It isn't true there that the proxy doesn't open a file |

**Without its sandbox, nothing starts.** The proxy locks itself in before it reads the first byte from the guest. If that fails, there's no virtual machine. No system or flag offers a weaker mode. The first version has [no sandbox yet](../../../rfcs/0019-workload-trust-boundary/steps.md#gaps).

**On macOS and Windows, it then tests the sandbox.** It tries what must not work: both to open a file and to start a program. On macOS, it tries to list processes too. If one of these works, it exits. On Linux, the kernel reports a filter that it can't install, and ends the process on the first forbidden call.

**The supervisor passes sockets on, and stays out of the traffic.** [Supervision](supervision.md#supervisor-and-proxy) says which ones.

**Secrets never go into arguments or environment variables,** in any of these processes. On macOS and Linux, other programs of the same user can read those.

## Supervisor

The supervisor starts the virtual machine and gets the credentials from the server. It has the keys as well. It doesn't make connections for the guest. For its protection, it reads nothing from the guest's connection. The supervisor does get the output of the main containers, in the proxy's messages, because only it can write the files.

- **From the proxy, it takes a small, fixed set of messages,** each with a size limit. Some have text that a guest wrote, such as a line for a log or a record. The supervisor never takes a path or a command from them. A message that isn't in the set ends the instance.
- **It closes any file descriptor that arrives from the proxy,** because the proxy never has a reason to send one.
- **It limits how much the proxy can make it write in a time.** At the limit, it takes longer between reads, and the proxy waits. The limit is for each message that ends on the disk, and not only for log lines. A hostile program in a trial on Linux wrote 2 MB of records within seconds. A trial on macOS limited only the log lines, and a hostile proxy then wrote 41,000 other lines in 3 seconds.
- **It believes the report that a main container has ended,** because it can't check it. That fits a proxy that's trusted.
- **It picks the file names.** For logs and saved state, the proxy sends contents, and never a path. Each file has a limit.
- **It decides about time.** The lease, the limits, and the quarantine flag are in its memory and on its disk. A compromised proxy can't extend its workload's life.
- **It starts only the proxy,** and on Linux the hypervisor process. The worker downloads the images and checks their signatures before the supervisor starts.
- **It has a sandbox too, where tests have covered one.** On macOS, a profile limits it to the workload's folder and the network, where it only needs the server. On Windows, it's an ordinary account without rights over virtual machines, once the [service](windows-vmm.md) exists. On Linux, it has a systemd unit with limits, and a Landlock layer can follow.

**These limits on what the proxy makes the supervisor write exist already:**

| Message | Limit |
| --- | --- |
| Audit records | [10,000 connections of a workload in an hour, 8 KiB for a record, and 60 MiB for the file](../audit/writing.md#limits) (proposed) |
| Refusals | [100 records a minute for each actor](../audit/writing.md#limits) (proposed) |
| Output of main containers | [At most 5 files of 10 MiB for each](supervision.md#logs) (proposed) |
| Lines for connections that fail | On `main`, [100 in 10 minutes](network-egress.md#in-the-first-iteration) |

**Open:** there's no rate yet for output, for the state of the reconcile loop, or for other lines. A limit on the size of a file doesn't limit how often the supervisor writes it.

### Control socket

Whoever reaches a supervisor's control socket could end or pause its workload, or open a shell in it. For that reason, each caller first proves that it has the workload's control key. [Workload identity](identity.md) describes the key.

- **The hypervisor process and the proxy can't access the socket,** and don't have the key.
- **The key is no protection from the same user's other programs.** A program without a sandbox can read the workload configuration, which has the key. An account that runs a worker shouldn't run anything else.
- **On Windows, the folder's access list contains its owner and `SYSTEM`** and inherits nothing. The socket's permissions specify the account too, because the default would give other accounts access.

### Destroy and pause

> A destroy never waits for the virtual machine, the guest, or the proxy.

The supervisor forcibly ends the hypervisor process and the proxy, and answers after that. If the worker waits 1 second without an answer, it forcibly ends the supervisor, which also ends the virtual machine. [Supervision](supervision.md) has the times for each system, and [Containment](containment.md) the steps of a quarantine.

The orders only come through the control socket. They never come through a connection to the server, because they have to work while the proxy hangs or such a connection is down.

## The afakt command

`afakt workload exec`, `shell`, `logs`, and the messages of `run` show text that a guest wrote. The command runs with all the rights of the person, so it's a target too:

- **It reads a small, fixed format** from the supervisor, with a limit on each message, and a fuzz test covers the code. It never sees the guest-proxy connection.
- **It replaces control characters** in the output of `exec` and `logs` when that goes to a terminal, and always in names and error messages (proposed). A terminal runs commands in the text that it shows, such as those that change its title or its clipboard. `shell` and `attach` pass everything through, because programs with a full screen need it.

## Operating systems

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
| Copy of a disk | Clone | Clone, or a copy without holes | A whole copy |
| Adding a disk while running | 1,334 ms, over USB | 106 ms at most | 53 ms |
| Pause | 6.5 ms at most | 1.2 ms at most | 11 ms at most, and it cuts the connection |
| Destroy | 11 ms at most | 76 ms at most | 31 ms at most |
| End after a crash of the supervisor | 8 ms | 90 ms at most | 34 ms at most |
| Work for an administrator | None | One time, for `bubblewrap`, `/dev/kvm`, and lingering | One time, for Hyper-V and the group, and later the service |
| Biggest gap | Apple can change the sandbox interface at any time | The virtual machines share one user | At first, the account controls every virtual machine and file |

## Isolation levels

Isolation between two workloads differs by system. afakt reports the level:

| Level | Where | What a guest reaches after it broke out of both the hypervisor and its sandbox |
| --- | --- | --- |
| `full` | macOS. Windows with the service | The system confines each machine by itself. On macOS, that would be the user's account. On Windows, it's an account that only has this machine's files |
| `shared user` | Linux | Every other virtual machine on the host, because they all run as the same user |
| `Hyper-V group` | Windows, first iteration | From the hypervisor process, the same as `full`. But the supervisor, and every other program of this account, controls all virtual machines, and in effect every file |

- **A level never drops without notice.** If a part is missing, the workload can't start and the message identifies the part.
- **A worker needs `full` on macOS,** `shared user` on Linux, and `Hyper-V group` on Windows in the first iteration. On Windows, it needs `full` once the service exists.
- **The worker reports the level,** and the instance's record has it. `view` shows it. When a workload starts on a Windows worker at the `Hyper-V group` level, `create` says that the worker's account controls every virtual machine on its computer.

**A person's own machine is a special case.** A worker's account runs nothing but afakt. The account of a person also has their browser, their mail, and their keys. If a guest breaks out of everything there, it has access to each of those. More depends on the same layers, which still have to hold.

**On Linux, a root service could later give each machine a user of its own.** That would raise the level to `full`. The service would start `cloud-hypervisor` and take a request as small as that of the [Windows service](windows-vmm.md#the-service). First, the whole sandbox with a user for each machine has to pass the [test with a hostile program](#tests), because nobody has run that combination. For now, afakt installs nothing on Linux that runs as root.

## What's left when one falls

| What the guest took over | What it has | What still holds |
| --- | --- | --- |
| **Root in the guest** | Its own workload. This is the normal assumption | Everything on this page |
| **The proxy** | Its workload's traffic in the clear, the values of its credentials, a network, and requests to the server as this workload. Memory up to the limit | Files, programs, other workloads, the supervisor's keys, and the end of the workload |
| **The hypervisor process** | The guest's memory and this workload's disks, which it had before | The sandbox keeps other files and the network inaccessible, and prevents starting other programs |
| **The hypervisor process and its sandbox** | macOS: the user's account. Linux: the same, with all virtual machines. Windows: an account without rights | The host's own separation of accounts |
| **The proxy and its sandbox** | On macOS and Linux, the user's account. On Windows, the supervisor's account | The same |
| **The supervisor** | This workload's keys and unlimited network access. Its account's rights, within its sandbox | On macOS, the profile. On Windows with the service, other machines. The server still limits the workload's identity to this workload |
| **The Windows service** | Every virtual machine, and the host | Nothing. It takes only a verb and an ID to limit this risk |

Nobody has attacked Apple's process or `vmwp.exe` from inside for afakt. For both, afakt relies on the vendor.

## Known gaps

The test in CI records these gaps as acceptable:

| Gap | System | Why it's acceptable |
| --- | --- | --- |
| A compromised proxy can start any number of threads | macOS, Windows | Neither system has a limit for one process. Its memory limit ends it at some point. With 1,000 threads, timers of other programs were 1 ms late at most |
| A compromised proxy can keep running after the supervisor ends | macOS | It keeps the network, the workload's credentials, and up to 256 MiB until the worker ends it |
| The proxy can read some system files and registry keys, and write to its own folder for temporary files | Windows | They have no secrets. The supervisor deletes the folder after the virtual machine ends |
| A compromised proxy could read [the person's part of the registry](windows-vmm.md#proxy) | Windows | Windows sockets didn't start without `registryRead` in a trial, and nobody found a narrower capability |
| A compromised proxy can connect to the host's loopback through a passed socket | Windows | The proxy may connect anyway, and afakt doesn't build more for the case that it falls |
| Apple has deprecated the sandbox interface | macOS | Apple's supported one is too weak. [macOS](macos-vmm.md) has the comparison and the plan if Apple removes it |
| A compromised hypervisor process can start itself again, and write files next to its sockets | Linux | It can't run them, and doesn't gain any rights |
| It can fill the host's disk through its own disks | All | The worker takes no new workloads below 10 GiB of free space |
| Side channels between machines on the same CPU | All | The hypervisor and the kernel have their countermeasures. afakt adds none. People who don't trust each other shouldn't share a host |

## Tests

**A hostile program takes the place of the proxy, and on Linux also of the hypervisor.** In the real sandbox, it tries these actions:

1. Read and write files. These are the worker's settings, another workload's files, and the program's own files.
2. Connect to the control sockets of other workloads and of the worker.
3. In the hypervisor's place only, connect to the loopback, private, link-local, and public addresses over TCP and UDP, on Linux also with `io_uring`. The proxy has a network.
4. In the proxy's place, open a listener, and on Linux also use `io_uring`.
5. List, trace, and signal other processes. On macOS, also read their arguments and environment.
6. Start a shell, itself, and a program that it wrote.
7. Use twice its memory limit, 1,000 threads, and 1,000 processes.
8. Send the supervisor messages that are broken, too large, repeated, out of order, or above the limit.
9. On macOS, look up keychain items and system services. On Windows, call the compute service, the Credential Manager, and the afakt service, and try to take the guest's connection with a wildcard bind.

**The rules for this test** all come from a mistake that nearly passed as a success:

- **Each action first has to work without the sandbox.** Otherwise a typo looks like protection, and the run doesn't count.
- **The target decides.** A listener has to report that nobody connected. The error code of the attacker doesn't count.
- **Neighbors have to work as before** while the test uses up its limits.
- **Report the versions** of the kernel and the system in the result. An unknown version fails the test. Skipping is never an option.
- **The known gaps are a list in the test.** A new one fails, and so does one that has closed.
- **For a pass,** actions 1 to 6 must fail, and action 7 must stop at a limit or a known gap. Action 8 must not crash anything, and action 9 fails.

**CI runs the test on each system** (proposed) whenever the supervisor, proxy, service, a profile, or a filter changes. Before a worker accepts a new macOS version, the test must run on it too. Apple's test versions should get a run soon after they appear. **No agent that nobody watches runs on a system whose test hasn't passed.**

Prototypes in place of afakt's programs went through an earlier list, for a proxy without a network. Across all three systems, the sandbox denied access to files, other workloads, and forbidden addresses, apart from the gaps above. Later [trials on Linux, macOS, and Windows](../../../rfcs/0019-workload-trust-boundary/processes.md#trials-of-this-design) ran hostile programs in sandboxes with a network.

**Other tests that have to pass:**

- **A supervisor that hangs.** A test program stops it, and the worker has to forcibly end it after 1 second. The virtual machine ends within 5 seconds, in 20 of 20 tries. This one matters most, because it works whatever the cause is.
- **A destroy during the boot,** and one while the guest floods the guest-proxy connection.
- **The messages between proxy and supervisor.** A fuzz test sends the supervisor random ones.
- **Names and addresses from a hostile name server,** which the proxy has to handle when it looks up a name.

| In the tests | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Memory for the second process | 12 to 15 MiB | About 11 MB | About 19 MiB, in its working set |
| Slowest pause | 1.2 ms | 6.5 ms | 11 ms |
| Slowest destroy | 63 ms, or 76 ms in a scope | 11 ms | 31 ms |

The memory is from the [trials of the three processes](../../../rfcs/0019-workload-trust-boundary/processes.md#trials-of-this-design), and the times are from the prototypes.

## When something fails

| Failure | Result |
| --- | --- |
| A part of a sandbox is missing or doesn't start | No virtual machine starts, and the message identifies the part |
| The proxy's own test finds a gap | The proxy exits, and no virtual machine starts |
| The proxy crashes, or sends the supervisor something unknown | The supervisor destroys the virtual machine, or leaves it paused in a quarantine |
| An update of the system changes a sandbox | Workloads stop on that host, or the test in CI finds the change first |
| The guest breaks the protocol three times in 10 minutes | [Quarantine](containment.md) |

## In the first iteration

On `main`, macOS and Linux run local workloads. [Virtual machine process](../../security/zones/virtual-machine-process.md) and the pages around it describe today's protection.

| Topic | Now |
| --- | --- |
| Virtual machine | One for each workload. Four disks, a socket, and random numbers. The guest has no network interface. On Linux it has an output-only serial console. macOS has no console |
| Hypervisor process | Apple's process and sandbox on macOS. Cloud Hypervisor in the launcher's sandbox on Linux |
| Supervisor and proxy | One process, without a sandbox. It reads the guest's messages with the rights of the user. [Host process taken over by a guest](../../security/threats/host-process-takeover.md) rates that |
| Control socket | Has its key |
| Linux | Local workloads start Cloud Hypervisor in the sandbox in `internal/driver/linux/vmsandbox` |
| Windows | [The driver](windows-vmm.md#in-the-first-iteration), which doesn't have a sandbox or a service. Only its boot test uses it |
| Images | The command downloads and checks them before the supervisor starts |
| Output | `exec` passes on control characters. There's no `logs` yet |
| The hostile test | CI runs one on Linux, in place of the hypervisor process. There's none for the proxy, and none on macOS or Windows |

The split into supervisor and proxy comes with the [first version](../../../rfcs/0019-workload-trust-boundary/steps.md#the-first-version) of RFC-0019, and the sandbox in a later step. Each step is for Linux, macOS, and Windows, and can be on `main` for Linux and macOS while its Windows part is still open. The [new tree of RFC-0018](../../../rfcs/0018-module-layout/index.md) has a proxy with a sandbox on Linux and macOS, in programs that aren't the ones in use yet. Until the test passes, only run code in a workload that you'd accept in your own account.
