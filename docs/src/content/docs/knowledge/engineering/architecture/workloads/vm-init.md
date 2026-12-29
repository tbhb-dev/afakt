---
type: Architecture
title: VM init
description: How the guest starts and restarts its programs, and saves its disks before it stops.
x-afakt-id: 01mag7azs8e41s7wcbgckwse6a
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T01:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.330
      model: anthropic:claude-sonnet-5-6
      effort: high
      surface: sdk-cli
      session: sha-256-64:62a5b28813a5f903
      at: "2026-12-24T02:47:06Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 7}
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/supervisor/shutdown-writes.yaml
    - ../../../../../../requirements/workload/memory-used-up.yaml
    - ../../../../../../constraints/landlock-single-ports.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# VM init

Inside each virtual machine, containerd, the guest agent, and the services of add-ons have to run before the first container can. In a Linux system, the first process, also called PID 1, is the init. Its job is to start these programs in the right order and restart them after a crash. It must stop them without losing files.

afakt uses [s6](https://skarnet.org/software/s6/) for it. s6 is a small set of programs that supervise other programs. This choice has the following reasons:

- **When PID 1 crashes, the kernel stops the whole virtual machine.** For that reason, PID 1 has to be small and well tested. The guest agent changes often, and a fault in it must not end the containers. In the first version, [it still does](#guest-agent-crashes).
- **afakt needs what s6 already has:** an order between services, a readiness signal, restarts, and an orderly stop. Add-ons bring more services, and each is only another small folder.

[Workload model](model.md) defines the terms on this page.

![The initial RAM disk hands over to s6-svscan, which is PID 1. Below it are a logger and one s6-supervise for each service. Two one-time steps run first, and bpf is the second of them. After bpf comes containerd. The guest agent and the services of add-ons start after containerd. The containers belong to the shims from containerd, and not to s6.](./vm-init.d2)

## Programs

| Program | Task | User |
| --- | --- | --- |
| [`s6-svscan`](https://skarnet.org/software/s6/s6-svscan.html) | PID 1. Starts the `s6-supervise` processes, and collects processes whose parent has ended | root |
| [`s6-supervise`](https://skarnet.org/software/s6/s6-supervise.html) | One for each service. Starts it, and starts it again when it ends | root |
| [`s6-log`](https://skarnet.org/software/s6/s6-log.html) | Keeps the output of all services, in memory | `log`, without rights |
| `containerd` | Runs the containers | root |
| `afakt-guest-agent` | The guest's side of the [VM control API](vm-control-api.md) | root |
| Services of [add-ons](add-ons.md) | Such as `dockerd` | root |

- **A container is never an s6 service.** The guest agent creates containers through containerd. Each container has a shim, a small process of containerd that stays when containerd itself restarts.
- **No program inside a container is one either.** The first process there is the [workload's command](container-init.md), or `catatonit`. s6 never sees it.
- **These programs all count as untrusted.** Root in the guest can stop or replace any of these programs. The host's safety doesn't depend on them. See [VM hardening](vm-hardening.md).

## Boot

| Step | What happens | Who does it |
| --- | --- | --- |
| 1 | Load the kernel and the initial RAM disk, the initrd | Host |
| 2 | Load the kernel modules, and then lock the kernel against more. Find the disks, check them, and mount the base with the system disk on top. [VM images](vm-images.md) has the details | `/init` in the initrd |
| 3 | [Switch](https://man7.org/linux/man-pages/man8/switch_root.8.html) to the mounted system, and start `/etc/s6-linux-init/current/bin/init` | `/init` |
| 4 | Start `s6-svscan` as PID 1, with the logger | [s6-linux-init](https://skarnet.org/software/s6-linux-init/) |
| 5 | Start all services in their order | [s6-rc](https://skarnet.org/software/s6-rc/) |
| 6 | Dial the host, and introduce itself | Guest agent |

In tests, it took about 0.7 seconds from PID 1 to a guest agent that answers. After step 6, the host sets the clock and hydrates the workspace through the control API.

## Services

s6-rc knows two types. A **`oneshot`** runs once and ends, while a **`longrun`** keeps running.

| Service | Type | Starts after | Ready when | Limit for the start |
| --- | --- | --- | --- | --- |
| `early` | `oneshot` | Nothing | It has ended with code 0 | 10 seconds (proposed) |
| `bpf` | `oneshot` | `early` | It has ended with code 0 | 10 seconds (proposed) |
| `containerd` | `longrun` | `bpf` (proposed) | It has sent `READY=1` | 20 seconds (proposed) |
| `afakt-guest-agent` | `longrun` | `bpf`, `containerd` | The program runs, and the host sees more when the guest agent dials | None |
| Services of add-ons | As the manifest says | `containerd`, and what the manifest lists | Its check in the [manifest](add-ons.md) passes | The timeout in the manifest |

### The service `early`

A shell script. It sets up what lives in the kernel and has no process behind it, so that a crash of the guest agent can't undo it:

- the file systems `devpts`, `cgroup2`, and `bpffs`,
- the loopback device `lo`, and the dummy device `afakt0` with the default routes for IPv4 and IPv6,
- the `nftables` rules that send outgoing connections to the guest agent, with the routing rule and the local route that they need. [Network egress](network-egress.md) explains them,
- `net.ipv4.ip_local_port_range=60000 61023`, because Landlock allows ports by number. Each port that a program gets when it doesn't ask for a specific one has to be in this range.

Nothing has to turn off Multipath TCP, which could go around the network rules of [Landlock](https://docs.kernel.org/userspace-api/landlock.html). The [guest's kernel](vm-images.md) doesn't have it.

### The service `bpf`

It runs `afakt-guest-agent bpf-pin`. That command loads the [BPF](https://docs.kernel.org/bpf/) programs that watch the connections of processes. It attaches them to the topmost cgroup and pins them under `/sys/fs/bpf/afakt`. [Process identity](process-identity.md) describes them.

**A pin keeps the programs in the kernel when no process uses them.** Connections still go to the guest agent's port while the agent is down. Nobody listens there, so they fail with `ECONNREFUSED`. Without the pins, 4 to 5 connections in each crash went out unseen in a test. With them, none did.

As long as the capture works with `nftables` rules alone, there's nothing to load, and the command ends at once. The service exists from the start anyway, so that the order never changes.

**containerd waits for `bpf`,** and with it every add-on. Otherwise, `dockerd` could start a container before the programs are in place.

### The service `containerd`

containerd reports that it's ready with [`sd_notify`](https://www.freedesktop.org/software/systemd/man/latest/sd_notify.html), the protocol of systemd. [`s6-notify-fd-from-socket`](https://skarnet.org/software/s6/s6-notify-fd-from-socket.html) translates that for s6.

### The service `afakt-guest-agent`

The VM image lacks this program. For each workload, the host adds it to the initrd. [VM images](vm-images.md) explains why. The run script of the service

- moves the guest agent into a cgroup of its own, because the BPF programs and the watch on open ports leave the guest agent's own connections out,
- sets the environment that tells the guest agent that s6 supervises it,
- starts the program.

If containerd doesn't answer, the guest agent dials its socket again until it does. That happens after each restart of containerd.

These parts of the guest agent need a process, so they stay in the guest agent, and stop working while it's down:

| Listener | Address |
| --- | --- |
| Name server for containers | `127.0.0.53` and `afakt0`'s own address, port 53. [Network egress](network-egress.md#name-lookups) says why there are two |
| Captured connections, from `nftables` | Port 15001 for TCP and UDP |
| Captured connections, from BPF | Port 14443 |

The guest agent also mounts the disks that arrive after the boot, and hydrates the workspace. It creates the containers too. Each of these is a call from the host. See [VM disks](vm-disks.md) and [VM control API](vm-control-api.md).

## Files and versions

- **The packages come from Alpine,** like the rest of the image, each pinned by its hash. The tests used Alpine 3.25 with s6 2.15.1.1, s6-rc 0.8.0.2, and s6-linux-init 1.2.0.2. `skalibs`, the library of s6, and `execline`, its small script language, come with them.
- **The build compiles the services** with [`s6-rc-compile`](https://skarnet.org/software/s6-rc/s6-rc-compile.html) and [`s6-linux-init-maker`](https://skarnet.org/software/s6-linux-init/s6-linux-init-maker.html). The guest gets the result.
- **The services of all add-ons are in this list,** even though their programs are on disks of their own. The boot starts only those that the workload requests.
- **It adds 1.14 MB** to the compressed image, and uses about 1.5 MiB of memory. For comparison, a guest agent used 9 to 11 MiB in a test, and containerd 39 to 42 MiB.

These settings differ from the defaults, which are for servers:

| Setting | Value | Reason |
| --- | --- | --- |
| `-q` | 1,000 milliseconds between `TERM` and `KILL` at the end | The default of 3 seconds makes each stop longer. With 1 second, 27 of 27 stops were clean |
| `-1` | Write the log to the console too | The console is there when the guest doesn't answer |
| `-N` | Keep the `/run` of the initrd | The files for the guest connection are there |
| `-u` | `log` | The logger doesn't need root |
| Ctrl-Alt-Del, signal `INT` | Power off. The default is a reboot | afakt never reboots a guest |
| Scripts `crash` and `finish` of `s6-svscan` | Power off. The default is a reboot | The same |
| `oom_score_adj` | -1000 for PID 1 and the `s6-supervise` processes | See below |

**When memory runs out,** the kernel ends the process with the [highest score](https://man7.org/linux/man-pages/man5/proc_pid_oom_score_adj.5.html). It must not be an `s6-supervise` process: s6 would start a new one, and that one would start its service a second time beside the first. To prevent that, `/init` sets the score to -1000 before it starts s6, and every run script sets it back to 0 for its own service.

**The logger's folder has to keep its owner.** If the build gives all files of the image to root, the logger can't write, and crashes again and again.

**The image and the guest agent have to fit each other,** because the scripts are in the image and the guest agent isn't. Both sides rely on the path of the program, the names of its environment variables, and the command `bpf-pin`. A number in the image's configuration, the [contract](vm-images.md#contract-with-the-guest-agent), covers them (proposed). If it isn't the one that `afakt-workload` expects, the machine doesn't boot. afakt has no code for older numbers.

## Restarts

| What ends | What s6 does | What else happens |
| --- | --- | --- |
| containerd | Starts it again, after 0.2 to 1.1 seconds in tests | Containers run on. The guest agent connects again and loads its list of containers. Tasks go on, because their shims hold them |
| The guest agent | Starts it again, after about 1 second | See the next section |
| A service of an add-on | Starts it again | The condition `AddonsReady` is false until the service's check passes |
| A process whose parent has ended | Collects it | Nothing |
| The first process of a container | Nothing | The container ends with it. The reconcile loop selects the next action, either a restart or the end of the workload. See [Supervision](supervision.md) |

- **At most one start each second, and without a limit on the number.** The host alone counts the starts of the guest agent, giving up after the third in 10 minutes (proposed). afakt doesn't leave that decision to the guest.
- **Dependencies are for starting and stopping only.** When containerd restarts, s6 doesn't restart the guest agent.
- **s6 doesn't notice a program that hangs.** A hung guest agent doesn't answer, and [silence doesn't end a session](supervision.md#unresponsive-guest). Calls fail at their time limits until somebody stops the workload.

### Guest agent crashes

**In the first version, a crash of the guest agent ends the workload.** The key for the guest connection was only in the memory of the old guest agent. s6 starts a new one, but it can't authenticate to the host. After 30 seconds, the workload is `lost`. The new guest agent saves the disks and powers off then, as after any 30 seconds without the host.

**The rest of this section applies once a restarted guest agent has its key.** Whether and how it keeps the key is an [open question](#open-questions).

For the host, such a crash is a broken session and not a lost guest, because the boot ID stays the same. Containers, containerd, and the pinned BPF programs survive. Output waits in the pipes, and a program with a full one waits too. The guest agent's memory doesn't:

| Lost | What happens then |
| --- | --- |
| The session with the host, and all streams on it | The guest agent dials again. The proxy continues streams from the last position |
| The list of the last 64 answers | The proxy sees from the number of starts that the list is gone. [Supervision](supervision.md) describes which calls it repeats |
| The timer of 30 seconds | The new guest agent starts it at once |
| Connections to the standard input of commands | The proxy opens them again |
| The listeners from the table before | Connections fail for about a second |
| Watches on ports | The proxy requests them again |
| The key for the guest connection | The guest agent reads it again. See [Open questions](#open-questions) |

The new guest agent takes these steps (proposed):

1. Start the timer of 30 seconds, as after a broken session.
2. Raise the number of its starts, in a file under `/run/afakt/agent/`. The number of the session is in the same folder.
3. Open the pinned BPF programs and their maps. It never loads them itself. If they're missing, the captured connections fail.
4. Listen again on the ports from the table before.
5. Load the containers and tasks from containerd, open the pipes with their output again, and go on writing the logs.
6. Read the certificates and the key for the guest connection again, dial the host, and authenticate.
7. Send the first message, with the boot ID from `/proc/sys/kernel/random/boot_id`, the number of starts, and the number of the session. The proxy accepts it. If the old session is still open, the proxy closes that one.
8. Open the control stream. That stops the timer from step 1.

Then it's the proxy's turn. It sets the guest's clock first. After that, it repeats the calls that had no answer yet, and the streams continue from their last position.

Each step has to work when the last guest agent's files are still there.

## Shutdown

**The guest returns the result of a `shutdown` only when the files are safe.** All processes that could write must have ended. The guest must have synced and unmounted the workspace, home, and scratch disks. From that answer on, the host may cut the power at any time.

The choice of the init matters less than this order. In tests, the host cut the power at the moment of the answer, while a container wrote to the disk:

| Order | Runs | Result |
| --- | --- | --- |
| Sync, then answer, while processes still run | 30 | Every disk needed a repair, and lines were missing |
| Answer, then let the init stop everything | 22 | Every disk needed a repair. In the later runs, the file was gone |
| End the processes, unmount, sync, then answer | 104 | Every disk was clean, and nothing was missing |

![The host starts its timer and sends the shutdown request to the guest agent. The guest agent sends the containers the signal to end. After the grace period it forcibly ends what's left. When no process remains, it unmounts the disks and syncs. Only then does it answer that everything is saved. After that, it asks s6 to power off, which stops the services in reverse order. The host destroys the virtual machine after the power-off, or 5 seconds later at the latest.](./vm-init-shutdown.d2)

| Step | What the guest agent does |
| --- | --- |
| 1 | Refuse new calls. Only `shutdown` itself can come again, and gets the same answer |
| 2 | Send `TERM` to the main processes and commands, through containerd. Main containers go first, and then the sidecars in reverse order. In a held container, only the commands get it at first. `catatonit` gets its `TERM` when the last of them has ended, or at once if none runs, because it ends right away and takes everything else with it. When a workload ends by itself, nothing is left to do here |
| 3 | Wait until all those processes have ended, and no longer than the grace period from the request |
| 4 | End everything that's left in the containers' cgroups with [`cgroup.kill`](https://docs.kernel.org/admin-guide/cgroup-v2.html), and wait until the cgroups are empty |
| 5 | Stop the services of add-ons with `s6-rc`, and all containers that they started |
| 6 | Delete the tasks in containerd, so nothing keeps a mount busy |
| 7 | Give free blocks back to the host with [`fstrim`](https://man7.org/linux/man-pages/man8/fstrim.8.html), for 3 seconds at most (proposed). Then write the next [disk generation](../workspaces/suspend-and-resume.md#disk-generation) to the workspace disk |
| 8 | Unmount the overlay of the workspace, and then the workspace, home, and scratch disks. Never with a lazy unmount, which reports success while files are still open |
| 9 | Sync, and check for errors |
| 10 | Answer |
| 11 | Run [`s6-linux-init-shutdown -p now`](https://skarnet.org/software/s6-linux-init/s6-linux-init-shutdown.html) |

After step 11, s6 takes over:

1. It stops the services in reverse order: the guest agent, containerd, `bpf`, and `early`. The services of add-ons have ended in step 5 already.
2. It sends `TERM` to every process that's left. That includes the shims, which don't end with containerd.
3. It waits 1 second, and sends `KILL`.
4. It unmounts the rest, syncs, and powers off.

The workspace, home, and scratch disks are safe before any of that. The system disk stays with the workload too. To give it time to sync, the host waits up to 5 seconds for the power-off (proposed). If it cuts the power earlier, the next boot repairs that disk from its journal. If the guest never answers, the supervisor's timer ends the virtual machine.

- **A disk that can't be unmounted, or an error while writing, makes the answer an error.** It identifies the disk. The host then knows that the save isn't confirmed. It still destroys the virtual machine, and the record says so (proposed).
- **Time:** in tests without `fstrim`, the median save took about 0.5 seconds. The slowest took 1.4 seconds, with a grace period of 0.5 seconds. The supervisor's timer is the grace period and 10 seconds (proposed). [Workload lifecycle](lifecycle.md) lists the limits.
- **Before the `shutdown`, the host fetches the changes and `/output`.** [Workload lifecycle](lifecycle.md#exit) has the whole order.
- **Suspending a workspace needs nothing more from the guest.** The worker packs the disks when the virtual machine is gone. See [VM disks](vm-disks.md).

**When the guest agent powers the machine off by itself, it takes the same path.** It never calls `reboot` in the kernel directly, because that would skip the save:

| Cause | Grace period |
| --- | --- |
| The host's `shutdown` | From the call |
| The guest couldn't reach the host for 30 seconds | 1 second (proposed), because the host destroys the machine 10 seconds later |
| The host refused the guest, because the builds don't match | None, since the containers haven't started yet |

**Signals to PID 1 go to s6, without the guest agent.** `INT` and `PWR` make it stop all processes, unmount, and power off, with 1 second between `TERM` and `KILL`. `TERM` has no effect. `ABRT` ends the virtual machine without a save, and only root in the guest can send it.

## When something fails

| Failure | Result |
| --- | --- |
| `early`, `bpf`, or the start of containerd fails | The guest powers off within seconds. The reason is on the console. The workload doesn't start |
| `s6-svscan` gives up | The guest powers off |
| PID 1 crashes | The kernel panics and restarts, without a save. On a Mac, a restart after the sign-in fails, because the supervisor has emptied the boot files, and the workload is `lost` with `the VM failed: the guest's kernel may have crashed`. Before the sign-in, the guest boots again, until the start fails after a minute |
| The guest reboots | The host sees the restart or another boot ID, and destroys the virtual machine. The workload is `lost` (proposed) |
| containerd hangs | The guest agent's calls to it time out. A `shutdown` still works, because the guest agent can empty the cgroups without containerd |
| The guest agent hangs | Calls fail at their time limits, and the workload stays until somebody stops it. The files on the disks are then as after a power cut |
| Memory runs out | The kernel ends a process in a container, or a service. s6 starts a service again |
| The system disk is full | Only afakt can fill it. The services still restart, and a save still works |

A guest that powers off during the boot is better than one that waits. The host would only notice after its 30 seconds, and couldn't tell why.

## Finding a problem

- **The console** has all messages of the boot and of the services. The host writes it to a file of limited size in the workload's folder, and never interprets it.
- **`/run/uncaught-logs/current`** has the same messages. `s6-log` rotates it, so it can't fill the memory.
- **`s6-rc -a list`** shows which services run. `s6-svstat /run/service/NAME` shows the state, the process ID, and the age of one.

A person gets there with `afakt workload debug`. See [Command execution](command-execution.md).

## Tests

Mistakes in this area are in settings and in the order, where unit tests don't find them. For that reason, CI boots each new image with the current guest agent, and each new guest agent on the newest image. It checks:

- each service starts, and the guest agent answers,
- a killed containerd comes back, and the container is still the same one. Its tasks and their streams go on,
- after a crash of the guest agent, the workload is `lost` after 30 seconds, and its disks are clean. Once the guest agent can keep its key, the proxy instead has a session again with the same boot ID. The host ends the workload after the third start in 10 minutes,
- a container writes without a pause while the host requests a `shutdown` and cuts the power at the answer. The disk is clean and has every line,
- the same with a container that ignores `TERM`,
- a held container without commands stops at once, and not after the grace period,
- a failed `early` or `bpf` powers the guest off,
- `INT` powers off and doesn't reboot,
- no connection gets out while the guest agent is down.

## In the first iteration

- **PID 1 is one Go program, `afakt-guest-init`,** with the work of the guest agent in it. If it crashes, the virtual machine ends. Networking comes first, inside this program. After that, s6 replaces it as PID 1, and the rest becomes `afakt-guest-agent`. Process identity and add-ons need that change.
- **The guest signs in to its host once.** The host adds the certificates of the boot to the initrd, in the folder `guestconn`. `/init` copies that folder to `/run/afakt`, which is in memory, because the rest of `/run` is on the scratch disk. `afakt-guest-init` deletes the files as soon as it has read them. It then tries to sign in for up to a minute.
- **It powers off when that session ends,** and first prints the reason on the console if something went wrong. It doesn't wait for a save that hangs. Without the folder `guestconn`, it prints one line and powers off at once.
- **The guest starts the network itself,** and not a service like `early`. `afakt-guest-init` first brings up `lo`. The guest then signs in. Its name server, `resolv.conf`, `afakt0`, and the capture rules follow with the first `container.create`, before the container exists. They start once in each boot, and the host connects the tunnels of captured connections to public addresses and to the model. [Network egress](network-egress.md#in-the-first-iteration) has a table with what a program sees.
- **s6 already runs, but only for a moment.** The initrd uses s6 and s6-rc to load the kernel modules and lock the kernel, and stops them before it hands over.
- **containerd doesn't restart,** and nothing collects processes whose parent has ended.
- **No program has an `oom_score_adj` of -1000.** The kernel never ends PID 1 for its memory. The container's memory limit keeps 384 MiB for containerd and the rest of the guest, or half of the memory if that's less. In tests with full memory, the kernel only ended programs in the container.
- **A `shutdown` already saves before it answers.** `afakt-guest-init` ends the containers, syncs, and makes the workspace disk read-only. In a held container, `catatonit` gets `TERM` once the first process of each running command has ended, or at once if none runs. If a command outlasts the grace period, `catatonit` gets `TERM` when that's over, before `KILL`. Processes get the call's grace period after `TERM`. If one is still there a second after `KILL`, the answer is an error, because that process may still write.
- **`delete` doesn't use `shutdown`,** and destroys the virtual machine directly.

[Local workloads](../../../../manual/explanation/workloads/index.md) describes what works today.

## Open questions

- **Where does the key for the guest connection stay, so that a restarted guest agent can use it?** [Workload identity](identity.md) has the options. Recommendation: `/run/afakt/guestconn/`, a folder in memory that only root can open and that no container gets. Until there's an answer, a crash of the guest agent ends the workload.
- **What happens to captured connections while the guest agent is down, with `nftables` alone?** The rules stay and the port has no listener, so they should fail, but nobody has tested it. Recommendation: test it in CI before the guest agent becomes a service.
- **Does a session continue after a crash of the guest agent?** The tests used stand-ins for the proxy and the guest agent, without authentication, and without calls to repeat. Recommendation: run the crash test with the real programs before s6 becomes PID 1.
- **Does this design work on each hypervisor?** The current versions of s6 have only run on macOS, with an arm64 guest. Recommendation: the boot test covers Cloud Hypervisor and Hyper-V before an image for them comes out.
