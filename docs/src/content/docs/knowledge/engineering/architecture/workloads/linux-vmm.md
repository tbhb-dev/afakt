---
type: Architecture
title: Virtual machines on Linux
description: How afakt runs a workload's virtual machine on Linux with `cloud-hypervisor` and without root, how it confines the processes, and what the host needs.
x-afakt-id: 01mag7azv0evfbd3kvdrvf2qb3
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:12:16Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T05:27:23Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 24}
x-afakt-paths:
  - internal/driver/linux/cloudhypervisor/
  - internal/driver/linux/vmsandbox/
  - internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor/
  - internal/modules/workloads/internal/osdrivers/linux/vmsandbox/
x-afakt-relations:
  describes:
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/worker/linux-kvm-access.yaml
    - ../../../../../../requirements/worker/unsupported-computer.yaml
    - ../../../../../../requirements/standard-folders.yaml
    - ../../../../../../requirements/supervisor/confined-machine-process.yaml
    - ../../../../../../requirements/supervisor/confined-reader.yaml
    - ../../../../../../requirements/supervisor/no-machine-left-behind.yaml
    - ../../../../../../constraints/landlock-versions.yaml
    - ../../../../../../constraints/linux-kvm-access.yaml
    - ../../../../../../constraints/linux-new-group.yaml
    - ../../../../../../constraints/linux-parent-end-signal.yaml
    - ../../../../../../constraints/linux-shared-copies.yaml
    - ../../../../../../constraints/linux-socket-path.yaml
    - ../../../../../../constraints/systemd-stop-ends-children.yaml
    - ../../../../../../constraints/ubuntu-user-namespaces.yaml
    - ../../security/controls/one-machine-per-workload.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Virtual machines on Linux

On Linux, afakt runs each workload in a virtual machine of [`cloud-hypervisor`](https://www.cloudhypervisor.org/), a small hypervisor on top of the kernel's own [Kernel-based Virtual Machine (KVM)](https://docs.kernel.org/virt/kvm/api.html). It's the only hypervisor that afakt supports there.

A guest that breaks out of its virtual machine controls the hypervisor process. Linux doesn't confine that process by itself, so afakt has to, and it does so without root. `bubblewrap` hides the host from it, Landlock limits its files, seccomp limits its system calls, and a cgroup limits its memory.

This page covers what's special about Linux. [Supervision](supervision.md) explains the processes, and [VM hardening](vm-hardening.md) explains what the confinement has to stop. The pages for [macOS](macos-vmm.md) and [Windows](windows-vmm.md) have the same sections.

![The worker talks to afakt-workload through the control socket. A systemd unit for one workload has three cgroups. The first holds afakt-workload, the second afakt-workload-proxy, and the third the hypervisor process with the guest, inside of three layers of confinement. afakt-workload passes sockets and messages to the proxy through a pipe, and the proxy connects to the Internet and to the server. afakt-workload starts the hypervisor process, and can freeze or end it. The guest connects through a Unix socket of afakt-workload, which passes the connection on to the proxy. In the workload's folder, the hypervisor process uses the kernel and the disks, and creates its sockets in the folder named run. Only afakt-workload can open the state files and the control socket.](./linux-vmm.d2)

## Comparison

[VM hardening](vm-hardening.md#operating-systems) compares macOS, Linux, and Windows.

## Processes

| Process | Program | Started by |
| --- | --- | --- |
| Supervisor | `afakt-workload` | systemd, when the worker asks |
| Proxy | `afakt-workload-proxy` | Supervisor |
| Hypervisor process | `cloud-hypervisor`, version 55.0 | Supervisor, through `bubblewrap` |

Workers need the pinned static `cloud-hypervisor` executable beside `afakt-workload`. A new version goes through the tests first. Its options and seccomp filters may have changed. The project fixes each version for 14 to 22 weeks only, so afakt has to move to a newer one about every three to five months.

Its driver, `cloud-hypervisor`, fits the [interface that all three systems share](supervision.md#virtual-machine-drivers). If it can't run, the start fails with `vmm-unavailable` and a list of what's missing. There's no fallback to another hypervisor.

### The systemd unit

Each supervisor gets a transient service from the [user's systemd manager](https://www.freedesktop.org/software/systemd/man/latest/systemd-run.html). The worker requests it, which doesn't take root rights.

| Setting | Reason |
| --- | --- |
| `Delegate=yes` | The supervisor may create cgroups below its own |
| `OOMPolicy=continue` | If the kernel ends the hypervisor process for its memory use, the supervisor stays and reports it |
| `NoNewPrivileges=yes` | No process of the unit can gain rights through a program with `setuid` |
| `MemoryMax=` the guest's memory and 768 MiB (proposed) | 256 MiB each for the supervisor, the proxy, and the hypervisor process |
| `TasksMax=512` (proposed) | The supervisor gets what the other two leave |

**The unit has no file system options.** With `PrivateTmp` or `ProtectSystem`, systemd starts the program under an AppArmor label that makes `bubblewrap` fail. The worker's own service can have these options, because a new unit doesn't take them over.

### Cgroups

The supervisor creates three cgroups below its unit and moves itself into the first. If the proxy or the hypervisor process runs out of memory, the supervisor stays, 10 of 10 times in a test.

| Cgroup | [Memory](https://docs.kernel.org/admin-guide/cgroup-v2.html) | Swap | Tasks |
| --- | --- | --- | --- |
| Supervisor | The unit's limit | The unit's limit | The unit's limit |
| Proxy | 256 MiB | None | 64 (proposed) |
| Hypervisor process | The guest's memory and 256 MiB (proposed) | None | 64 (proposed). Tests showed 15 at most |

- **A workload's spec can [allow its proxy more memory](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload),** once a later step brings those limits.
- **Swap has to be off,** with `memory.swap.max=0`. With swap, a hypervisor process over its limit moved 250 MiB there and ran on, 3 of 3 times. Without, the kernel ended it.
- **The 256 MiB on top** come from a test with a small guest of 512 MiB. A lower limit wasn't part of it, and larger guests need a test of their own. Don't derive the number from `memory.peak`, because the file cache fills whatever is there.
- **Never start a process in a cgroup after killing it.** The start succeeds, and the kernel then kills the new process at once. Remove the cgroup and create it again.

## Confinement

### Hypervisor process

From the outside in, these layers surround the hypervisor process, and an ordinary user can set them up:

| Layer | What it does |
| --- | --- |
| Cgroup | Limits memory and tasks. Freezes and kills |
| [`bubblewrap`](https://github.com/containers/bubblewrap) | Gives the process its own [namespaces](https://man7.org/linux/man-pages/man7/user_namespaces.7.html) for users, files, network, processes, and more. The network one is empty |
| afakt's launcher | Applies [Landlock](https://docs.kernel.org/userspace-api/landlock.html) and a [seccomp](https://docs.kernel.org/userspace-api/seccomp_filter.html) filter, then becomes `cloud-hypervisor` |
| `cloud-hypervisor` | Applies [filters for each of its threads](https://github.com/cloud-hypervisor/cloud-hypervisor/blob/96bd3afd6d618102dcd4ca4782276468bb62f3ab/docs/seccomp.md) and [its own Landlock rules](https://github.com/cloud-hypervisor/cloud-hypervisor/blob/96bd3afd6d618102dcd4ca4782276468bb62f3ab/docs/landlock.md) |

**`bubblewrap` is the layer that hides other sockets.** In a test without it, a hostile program in place of the hypervisor connected to the control sockets of other workloads and of the worker, the sockets of other virtual machines, systemd, and the system's log.

The launcher is `afakt-workload` in another mode, and not a separate program. The [launcher in a container](container-init.md#the-launcher) is a different one. This one has two steps, one outside and one inside of `bubblewrap`:

```sh
# The supervisor starts this in the third cgroup.
afakt-workload launch-hypervisor $HYPERVISOR $VM/ro $VM/disks $VM/run <options>

# It turns into this.
/usr/bin/bwrap --unshare-user --unshare-net --unshare-pid --unshare-ipc --unshare-uts --unshare-cgroup \
  --disable-userns --cap-drop ALL --die-with-parent --new-session --clearenv --chdir / \
  --ro-bind $AFAKT_WORKLOAD /launcher --ro-bind $HYPERVISOR /cloud-hypervisor \
  --ro-bind $VM/ro /images --bind $VM/disks /disks --bind $VM/run /sockets \
  --proc /proc --dev /dev --dev-bind /dev/kvm /dev/kvm \
  --remount-ro /dev --remount-ro / -- \
  /launcher confine-hypervisor <options>
```

- **`bubblewrap` always comes from `/usr/bin/bwrap`.** The launcher refuses anything there that isn't a regular file. From 24.04 on, Ubuntu [gives a program without an AppArmor profile no capabilities in a user namespace](https://documentation.ubuntu.com/release-notes/24.04/). From 25.04 on, it has an active profile for that path alone.
- **The environment is empty.** The supervisor passes in one open file, the pipe for the console.
- **Both binaries are static,** because the sandbox has no libraries.
- **`--die-with-parent`** ends everything in the sandbox when the supervisor ends.

**Landlock** then allows this much:

| Path | Rights |
| --- | --- |
| Launcher and `cloud-hypervisor` | Read, execute |
| `/images` | Read, list |
| `/disks` | Read, write, shorten, and list, but not create |
| `/sockets` | The same, and create and remove sockets and plain files |
| `/dev/kvm` | Read, write, `ioctl` |
| `/dev/null`, `/dev/urandom` | Read, and write to `/dev/null` |
| TCP | Nothing |
| Signals, abstract sockets | Only within the sandbox |

- **`/sockets` allows plain files** because `cloud-hypervisor` makes a lock file there. Its own Landlock rules need the folder too. Without that rule, a reboot in the guest failed.
- **Newer kernels could do more.** Version 9 of Landlock, in Linux 7.1, has rules for Unix sockets with a path, and version 10, in 7.2, has rules for UDP. Today, `bubblewrap` and the filter cover those.

**The launcher's seccomp filter** refuses these calls:

- `io_uring`, because it gets around filters on single system calls
- reading, tracing, or controlling other processes, with `ptrace`, `process_vm_readv`, `pidfd_open`, and their relatives
- new namespaces, with `unshare`, `setns`, or flags to `clone`. For `clone3` the answer is `ENOSYS`, so programs fall back to `clone`
- hard links and symbolic links
- all sockets but Unix ones
- signals to other processes. `tkill` is the exception, because C libraries use it for threads. Without it, each pause hung in a test. Landlock keeps its signals inside the sandbox
- system calls of another architecture, 32-bit ones included

A filter sees numbers only, and can't read the address or path that a call points to. For files and signals, Landlock does that.

In a test, a hostile program ran in place of `cloud-hypervisor`, with every layer on. It couldn't get to another workload's files, sockets, processes, or virtual machine. Neither could it use the network or systemd. Starting it from a user service gave the same result. It could start itself again. The real `cloud-hypervisor` can't, because its own filters refuse `execve`.

### Proxy

The sandbox around the proxy comes in a [later step](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps) than the two processes. The proxy needs little from the kernel: memory, time, the sockets that it gets, and the network. It gets an allow list, and any other system call kills it.

| Group | Allowed |
| --- | --- |
| Data | `read`, `write`, `close`, `fstat`, `splice`, `recvmsg`, `recvfrom`, `shutdown`, `dup`, `dup3`, `pipe2`, `eventfd2`, `getrandom` |
| Waiting | `epoll_create1`, `epoll_ctl`, `epoll_wait`, `epoll_pwait`, `futex`, `nanosleep`, `clock_nanosleep`, `restart_syscall` |
| Time | `clock_gettime`, `timer_create`, `timer_settime`, `timer_delete`, `setitimer` |
| Go's runtime | `sched_yield`, `sched_getaffinity`, `getpid`, `getppid`, `gettid`, `rt_sigaction`, `rt_sigprocmask`, `rt_sigreturn`, `sigaltstack`, `munmap`, `madvise`, `exit`, `exit_group` |
| Socket details | `getsockopt`, `getsockname`, `getpeername` |
| Network | `connect` |

Some calls depend on their arguments:

| Call | Condition |
| --- | --- |
| `mmap`, `mprotect` | Without `PROT_EXEC` |
| `clone` | Threads only. `clone3` gets `ENOSYS` |
| `tgkill` | Only the proxy's own process |
| `socket` | TCP and UDP over IPv4 and IPv6 only, and the protocol has to be 0, TCP, or UDP |
| `fcntl` | `F_GETFL`, `F_SETFL`, `F_GETFD`, `F_SETFD`, `F_DUPFD_CLOEXEC` |
| `setsockopt` | The levels `SOL_SOCKET` and `IPPROTO_TCP`. At the level `IPPROTO_IPV6`, only `IPV6_V6ONLY` |
| `prctl` | `PR_SET_VMA`, which names memory. The proxy can't clear its parent-death signal |

- **It's an allow list because a deny list failed.** In a test, the filter only refused `connect` and the calls that send. `io_uring` then sent data to another address.
- **The protocol needs a check of its own.** With only the family and the type, a socket for pings got through in a trial.
- **`connect` is the only call of the network.** No connection in a trial called `sendto` or `sendmsg`. With them, a hostile program got a UDP listener in the full sandbox. Without them, the filter killed it.
- **Go sets `IPV6_V6ONLY` on every IPv6 socket.** In a trial without that option, the first such socket killed the proxy.
- **Still refused are** files, programs, Unix sockets, `netlink`, `vsock`, raw sockets, sockets for pings, and `io_uring`.
- **The filter doesn't sort addresses.** It can't read them, and the proxy checks each one itself.
- **Landlock comes on top.** It handles the rights on files, listening on TCP, abstract Unix sockets, and signals, and doesn't allow any of them. It doesn't handle outgoing TCP, because the filter allows that. From version 8, it applies [to all threads at once](https://docs.kernel.org/userspace-api/landlock.html). The filter does the same with `SECCOMP_FILTER_FLAG_TSYNC`.
- **The filter exists for x86_64 only.** Nobody has tried `arm64`.
- **There's no self-test,** unlike on the other systems. The kernel reports a filter that it can't install.
- **A trial on Linux used the list with a network,** and ran a hostile program in the proxy's place. The sandbox refused everything on the list of what it has to refuse. Raw sockets, `unshare`, and `vsock` also failed without the sandbox. Those three don't prove anything.
- **The proxy has to do some work [before the filter is on](../../../rfcs/0019-workload-trust-boundary/processes.md#before-the-proxy-locks-itself-in),** or a later call kills the proxy.
- **The trial didn't try** the supervisor's own unit against a hostile hypervisor process.

### Supervisor

The supervisor has its unit with limits, and no sandbox. Its work includes starting programs and connecting to the server. A Landlock layer for it may come later, and nobody has tried one.

## Boot

The driver passes these options:

```sh
--api-socket path=/sockets/api.sock \
  --kernel /images/kernel --initramfs /images/initrd --cmdline "console=ttyS0 …" \
  --cpus boot=N --memory size=NM,thp=off --vsock cid=3,socket=/sockets/v.sock \
  --disk path=/images/base,readonly=on,image_type=raw,serial=afakt-base … \
  --serial tty --console off --guest-reset-action exit-vmm \
  --landlock --landlock-rules path=/images,access=r path=/disks,access=rw path=/sockets,access=rw
```

| Option | Reason |
| --- | --- |
| `image_type=raw` | The hypervisor doesn't guess the format from contents that the guest wrote |
| `thp=off` | This turns large memory pages off. With them, guests froze for a while on a host with fragmented memory |
| `--guest-reset-action exit-vmm` | A reboot in the guest ends the virtual machine. Without it, the guest would restart in place |
| `--serial tty` | The console goes through a pipe to a file with a size limit |

- **Start the hypervisor process from a thread that doesn't end before it.** The kernel sends the [parent-death signal](https://man7.org/linux/man-pages/man2/PR_SET_PDEATHSIG.2const.html) when the thread that started the child ends, even if its process goes on. In Go, that means a goroutine with `runtime.LockOSThread`.
- **The kernel** is afakt's own, from the target `virtio-amd64`. It needs `CONFIG_PVH` for the direct boot, and `CONFIG_HOTPLUG_PCI_ACPI` for disks that arrive later. [VM images](vm-images.md) covers how afakt builds it.

## Disks

[VM disks](vm-disks.md) lists the disks, their sizes, and how the host makes them. On Linux:

- **Each disk is a raw file** and a block device. The guest finds it by its serial number, `afakt-` and the name of the disk. The device allows 20 bytes for that, so a name has up to 14 characters.
- **A copy shares its blocks** with the original if the file system can do that, through [`FICLONE`](https://man7.org/linux/man-pages/man2/ioctl_ficlone.2.html). The file systems `xfs` and `btrfs` can. On ext4, afakt copies only the parts with data.
- **Deleted files give their space back.** The hypervisor passes the guest's discards on to the file on the host.
- **A disk can join a running virtual machine.** The supervisor puts the file into `ro/` or `disks/`, where it appears in the sandbox at once. Then it calls [`vm.add-disk`](https://github.com/cloud-hypervisor/cloud-hypervisor/blob/96bd3afd6d618102dcd4ca4782276468bb62f3ab/docs/hotplug.md) on the API socket. That took 22 ms as the median, and 106 ms at most. `vm.remove-device` takes the disk away again.

## Connection to the guest

The guest always connects to the host. The hypervisor turns a connection to vsock port 29173 into one to the [Unix socket](https://github.com/cloud-hypervisor/cloud-hypervisor/blob/96bd3afd6d618102dcd4ca4782276468bb62f3ab/docs/vsock.md) `v.sock_29173`. The host's kernel doesn't have to support vsock.

- **The supervisor listens on the socket before the boot,** so it's ready when the guest is.
- **It passes each connection that it accepts on to the proxy** with [`SCM_RIGHTS`](https://man7.org/linux/man-pages/man7/unix.7.html), without reading from it.
- **Never follow a link into the folder `run/`.** A compromised hypervisor process can write there. In a test, it swapped a socket for a link, and a plain `connect` ended up in another virtual machine. Open the path with `O_PATH` and `O_NOFOLLOW`, check that it's a socket, and connect through that descriptor.

## Folders

| Folder | Contents |
| --- | --- |
| `$XDG_DATA_HOME/afakt/workloads/` | Disk templates for workloads |
| `$XDG_DATA_HOME/afakt/local/` | Disks and state of each workload |
| `$XDG_STATE_HOME/afakt/` | Logs |
| `$XDG_CACHE_HOME/afakt/` | Downloaded images and kernels |
| `$XDG_CONFIG_HOME/afakt/` | Configuration |
| `$XDG_RUNTIME_DIR/afakt/` | Control sockets. Without that variable, use `$XDG_STATE_HOME/afakt/run/` |

These variables come from the [specification for base directories](https://specifications.freedesktop.org/basedir/latest/). A worker that runs as a system service takes `STATE_DIRECTORY`, `LOGS_DIRECTORY`, and `RUNTIME_DIRECTORY` from [systemd](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html) instead.

The sandbox contains these folders of the virtual machine:

| Folder | Contents | Rights of the hypervisor process |
| --- | --- | --- |
| `ro/` | Hard links to all read-only files, such as the kernel | Read |
| `disks/` | Hard links to the writable disks | Read and write what's there |
| `run/` | `api.sock`, `v.sock`, and `v.sock_29173` | Create sockets and a lock file |

The other files of the workload, the control key, and the control socket stay outside.

- **Hard links need one file system.** If the image cache is on another one, the start fails.
- **The path of a Unix socket** has 107 bytes at most in Go. [Linux takes 108](https://man7.org/linux/man-pages/man7/unix.7.html).

## Pause and end

| Action | How | Longest time in tests |
| --- | --- | --- |
| Pause | Write 1 to `cgroup.freeze` | 1.2 ms |
| Destroy | Write 1 to `cgroup.kill`, then wait until the cgroup is empty | 63 ms, or 76 ms in a scope |
| Reboot or power off in the guest | The hypervisor process exits with status 0 | 117 ms |
| The supervisor crashes | Parent-death signal, passed on by `--die-with-parent` | 86 ms, or 90 ms in a scope |

Each is the worst of 20 tries. The kernel does the freeze alone, so it also works against a compromised process.

**Wait for the empty cgroup.** The outer process of `bubblewrap` exits first, while `cloud-hypervisor` still holds the locks on its disks.

## Host requirements

| Need | Reason | Set up by |
| --- | --- | --- |
| x86_64 and Linux 7.0 or later | Version 8 of Landlock | Owner of the host |
| The distribution's `bubblewrap` package. On Ubuntu, 26.04 or later | The path `/usr/bin/bwrap` and its active AppArmor profile. Ubuntu 26.04 also has [Linux 7.0](https://packages.ubuntu.com/resolute/linux-image-generic). In Ubuntu 24.04, that profile is [an extra that isn't active](https://packages.ubuntu.com/noble-updates/all/apparmor-profiles/filelist) | An administrator, once |
| `/dev/kvm` open to the user's systemd manager | A service gets its groups from the manager and not from the shell | An administrator, once |
| [Lingering](https://www.freedesktop.org/software/systemd/man/latest/loginctl.html) for the worker's user | The manager then runs without a login | An administrator, once |

An administrator sets up a worker with Ubuntu 26.04 or later like this:

```sh
sudo apt-get install bubblewrap
sudo usermod --append --groups kvm USER
sudo loginctl enable-linger USER
```

**Restart the host afterwards.** A systemd manager that already runs doesn't notice the new group.

### Checks

`afakt-workload check` tests the host. The worker runs it in a transient unit with the settings of a real one, because its own unit may have other rights.

| # | Check | Message if it fails |
| --- | --- | --- |
| 1 | A user unit starts and may limit memory and tasks | `no user service manager`, or the control that's missing |
| 2 | Landlock has version 8 or later | `needs kernel 7.0` |
| 3 | `bubblewrap` runs with the exact options | Its error, and `install the bubblewrap package` |
| 4 | In the sandbox, `/dev/kvm` opens and creates an empty virtual machine | `the user manager can't open /dev/kvm`, and how to fix it |
| 5 | A cgroup takes a memory limit without swap, freezes, and dies. The check makes one of its own and removes it, so that no virtual machine starts in a killed one | The step that failed |
| 6 | `cloud-hypervisor` has the pinned digest | `wrong version` |

If one fails, the worker tells the server that this host can't run virtual machines, and why. There's no weaker level. The check doesn't boot a guest. CI does that for each version of the kernel and the hypervisor. It runs when the worker starts, and after each start that fails before the guest connects. `afakt doctor` prints the same report.

## When something fails

[Supervision](supervision.md) has the general rules. On Linux, these come on top:

| Failure | Result |
| --- | --- |
| Any of checks 1 to 6 fails | The worker reports what's missing and doesn't start a virtual machine. There's no weaker mode |
| The hypervisor process goes over its memory limit | The kernel kills it. The supervisor reads `oom_kill` in `memory.events` before it removes the cgroup. Exit status 137 alone says only that something sent `SIGKILL` |
| The proxy makes a call outside its list | The kernel kills it, and the supervisor destroys the virtual machine |
| The supervisor crashes | The hypervisor process gets its signal. The worker stops the unit, which removes the rest |

## What it doesn't stop

- **Other programs of the same user.** Every virtual machine on the host runs as the same user. A program of that user outside a sandbox can read the memory of each one, and stop it. Never run untrusted code as that user. Because of this gap, the isolation level is `shared user` and not `full`. A small root service could give each virtual machine a user of its own, and afakt may add one later.
- **Changes to the workload's own disks.** A compromised hypervisor process can write to them. It can also fill the host's file system through them.
- **Files in `run/`.** It can write plain files there, but can't run them.
- **Attacks on the kernel** through the system calls that the proxy and the hypervisor need.
- **Load on CPUs and storage.** Neither has a limit yet.

## Tests that have to pass

A prototype passed these on one host, from a systemd service. The first, third, and fourth also passed from a scope. The prototype had a stand-in for the supervisor, and another launcher. The rows with a star run again with the real programs (proposed).

| Test | Passes if |
| --- | --- |
| Boot, run something, and power off * | 20 of 20, and `cloud-hypervisor` exits with status 0 |
| Add and remove a read-only and a writable disk | 20 of 20, and the contents match |
| Freeze, then destroy * | 20 of 20, each below 500 ms, and the cgroup is empty |
| Kill the supervisor with `SIGKILL` * | The virtual machine disappears within 1 second, 20 of 20 |
| Stop the worker's unit | The virtual machine runs on, 10 of 10 |
| Make the hypervisor process go over its memory limit * | The kernel ends it, and the supervisor reports the reason |
| Reboot the guest | `cloud-hypervisor` exits, 20 of 20 |
| The [hostile program](vm-hardening.md#tests) in its place * | It reaches nothing that isn't on the list of known gaps |

### Not tested yet

- a distribution other than Ubuntu 26.04, a second host, and WSL2
- a guest with more than 512 MiB of memory, or one that writes much to its disks while its memory limit is close
- the whole sandbox on `arm64`, and on Linux 7.1
- a destroy during the boot
- a scope on a host where the shell and the systemd manager have different groups
- joining the `kvm` group on a host that's running
- the speed of disks without `io_uring`, which the hypervisor replaces with another method

## In the first iteration

On `main`, the first iteration is `--local`. Linux follows macOS there. On the main branch, [the driver](https://github.com/tbhb-dev/afakt/tree/4bdc63317f12c9eb92ae1d9ac41c3feac8862c0a/internal/adapter/outbound/cloudhypervisor) starts a virtual machine in the launcher's sandbox and destroys it. Before a start, it checks the hypervisor, the launcher, `bubblewrap`, user namespaces, Landlock, and `/dev/kvm`, and names the first that's missing. On Linux amd64, local workload commands use this driver. The boot test doesn't use it: it starts the `amd64` guest that the new module tree pins through [that tree's driver](https://github.com/tbhb-dev/afakt/tree/1fbf175c8d9383fa91085457ccb456ef84ae2760/internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor), with the pinned `cloud-hypervisor`. The guest [signs in](vm-control-api.md#in-the-first-iteration) with the certificates of its boot, as on a Mac. Further boots cover a guest with another boot's certificate, a closed session, a destroyed virtual machine, and the death of the process that started it. CI runs that test on `amd64` on `main`, and on a change that affects it.

The driver links to the initrd that has the guest's key. When the guest has signed in, the test empties that file, so the driver's link is empty too.

- **The launcher exists,** with [`bubblewrap`, Landlock, and seccomp](https://github.com/tbhb-dev/afakt/tree/f8af6eec57b3f14c23468530297a42dac9393b8e/internal/adapter/outbound/vmsandbox). It checks the version of Landlock, and that `bubblewrap` can make a user namespace. The two `--remount-ro` options are missing, and its filter allows `setns` and `pidfd_open`. The supervisor starts it for each local workload.
- **`afakt-workload check` doesn't exist yet.**
- **There's no systemd unit and no cgroup.** The scope is the last step.
- **A pause doesn't exist.** A guest that has to go gets killed.
- **The driver has no use for the API socket yet,** because all disks are there at boot.
- **There's no proxy.** The supervisor reads the guest's messages itself.
- **The proxy of the new tree, `afakt-workload-proxy-next`, hasn't run in this filter.** It looks up names with the host's file and lists the network interfaces. It also dials the server by itself. In this filter, each of these would end it. It still has to take the server's connection, and the host's networks and name servers, [from the supervisor](../../../rfcs/0019-workload-trust-boundary/processes.md#information-from-the-supervisor). It also has to do the [steps before it locks itself in](../../../rfcs/0019-workload-trust-boundary/processes.md#before-the-proxy-locks-itself-in).
