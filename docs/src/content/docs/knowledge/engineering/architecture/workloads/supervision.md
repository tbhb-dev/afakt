---
type: Architecture
title: Supervision
description: The host processes behind a workload. Covers the supervisor and its proxy, their start and their end, the drivers for each hypervisor, an unresponsive guest, adoption after a restart, logs, and local workloads.
x-afakt-id: 01mag7azrwe9q8ysz34z8nmzas
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:39:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T03:39:33Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 3}
x-afakt-paths:
  - internal/adapter/inbound/temporalworker/
  - internal/bootstrap/worker/
x-afakt-relations:
  describes:
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/local-without-server.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/logs-command/workload-logs.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/workload-name.yaml
    - ../../../../../../requirements/ended-workload-files.yaml
    - ../../../../../../requirements/private-files.yaml
    - ../../../../../../requirements/standard-folders.yaml
    - ../../../../../../requirements/supervisor/computer-sleep.yaml
    - ../../../../../../requirements/supervisor/confined-reader.yaml
    - ../../../../../../requirements/supervisor/connection-comes-back.yaml
    - ../../../../../../requirements/supervisor/create-keeps-running.yaml
    - ../../../../../../requirements/supervisor/no-machine-left-behind.yaml
    - ../../../../../../requirements/supervisor/paused-workload.yaml
    - ../../../../../../requirements/worker/ended-workload-is-lost.yaml
    - ../../../../../../requirements/worker/failed-create-stops.yaml
    - ../../../../../../requirements/worker/restart-keeps-workloads.yaml
    - ../../../../../../requirements/worker/stuck-supervisor.yaml
    - ../../../../../../constraints/systemd-stop-ends-children.yaml
    - ../../security/controls/stop-without-the-guest.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Supervision

Each running instance of a [workload](instances.md) has a process on the host that starts its virtual machine and stays with it until the machine is gone. This process is the **workload supervisor**, `afakt-workload`. It exists so that a workload doesn't depend on anything else on the host: a worker can restart or get an update while its workloads run on, and a crash of one supervisor ends one instance.

A hostile guest attacks the program that reads its messages first. For that reason, the supervisor doesn't read them. It has a child for that, the **workload proxy**, `afakt-workload-proxy`, which has nearly no rights on the host.

[Workload model](model.md) defines the other terms.

![The afakt server sends jobs to the worker, of which each host has one. The worker connects to afakt-workload through the control socket. For a local workload, the afakt command does that itself. On the host, each instance has three processes: afakt-workload starts afakt-workload-proxy and copies bytes to it, and starts and stops the hypervisor process. That process runs the guest. The guest connection comes from the guest agent and goes to afakt-workload as raw bytes. afakt-workload also has a connection to the server.](./supervision.d2)

## Processes

| Process | Number | What it does | What it can't do |
| --- | --- | --- | --- |
| Worker | One for each host | Takes jobs from the server. Downloads images and prepares disks for a supervisor and starts it, or adopts a running one | Read guest data |
| Supervisor | One for each instance | Starts and ends the virtual machine. Keeps the keys, the time limits, and the files. Makes all network connections | Parse guest data. Start any program but the proxy, and the hypervisor process on Linux |
| Proxy | One for each virtual machine | Reads everything from the guest. Runs the reconcile loop | Open a file, a socket, or a program |
| Hypervisor process | One for each virtual machine | Runs the guest's CPUs and devices | Reach the files of other workloads |

On macOS and Windows, the hypervisor process is part of the system. On Linux, it's [`cloud-hypervisor`](https://www.cloudhypervisor.org/). [macOS](macos-vmm.md), [Linux](linux-vmm.md), and [Windows](windows-vmm.md) have the details, including how each system confines the processes.

### Supervisor and proxy

| Work | Process |
| --- | --- |
| Encryption and HTTP/2 on the guest connection, control messages, output of commands | Proxy |
| The model endpoint | Proxy |
| The reconcile loop: start order, restarts, probes, completion | Proxy |
| The key of the host certificate of the guest connection | Proxy. It's new for each boot, and useless for any other workload |
| The certificate for the server, and the encrypted connection to it | Supervisor. The proxy is the HTTP/2 client on it, and opens the streams through a pipe |
| Resolving names, checking the network rules, and connecting | Supervisor |
| Starting, pausing, and destroying the virtual machine | Supervisor |
| The lease and the quarantine flag | Supervisor. A proxy under the guest's control can't extend its own life |
| Files: the highest run of its worker, the quarantine flag, logs, the state of the reconcile loop, and a journal of calls (proposed) | Supervisor. It picks the names and limits the sizes |

**The supervisor copies bytes, and never hands over a socket.** The guest's connection and each network connection end in the supervisor. All that the proxy has is pipes. To open a connection, it sends the supervisor a name with a port and a protocol, and the supervisor checks the rules and connects.

This applies to three kinds of connection:

- **Network connections,** over the Transmission Control Protocol (TCP) and the User Datagram Protocol (UDP). Each UDP packet keeps its boundary.
- **The connection from the guest.** On macOS, an object of Apple's framework owns the socket, so it's safer in one process.
- **The [supervisor connection](network-egress.md#supervisor-connection).** The supervisor has its encryption key anyway.

Passing the sockets themselves would be a little faster, but it isn't safe everywhere:

| System | What a test program did with a passed socket |
| --- | --- |
| Linux | Sent to another address through `io_uring`, because the filter only refused `connect` and the calls that send. A complete allow list stopped it |
| macOS | Nothing, in every try. But if the supervisor exits, the proxy still has the socket |
| Windows | Disconnected it and connected it to another address, even inside the strictest sandbox |

Copying also makes it simple to cut a workload off, because the supervisor only has to close its ends.

**The messages between them** are a small, fixed set, and each has a size limit. Anything else ends the workload.

**The cost is small,** as tests with a virtual machine showed. One process took 17 to 28 MiB of memory for each workload before the split. The last column is what the second one adds:

| System | Speed with copying, compared to one process | More resident memory for each workload |
| --- | --- | --- |
| Linux | 91% up (89 instead of 98 MiB/s), 99% down (158 instead of 160 MiB/s) | 8.5 to 12.3 MiB |
| macOS | Unclear. The host was busy, and the results varied too much | About 15 MiB |
| Windows | 97% in both directions | 11.2 MiB, and 48 MiB that Windows reserves |

The first command came 4 to 29 ms later. The limits are 80% of the speed, and 20 MiB of resident memory (proposed). Nobody has measured CPU use across concurrent streams yet. A test with 100 streams has to do that before the design counts as proven.

**Why two processes, and not more?** The program that parses hostile bytes has to be alone, and the program that controls the virtual machine has to survive it. Putting keys in a third process would add an interface and protect nothing new (the key set is small). A separate process for network requests wouldn't help either. They share one connection with everything else from the guest, and the supervisor does the connecting.

## Start

| Step | What happens | Who does it |
| --- | --- | --- |
| 1 | Create the workload's folder, and take the lock on its lock file | Worker, or `afakt` with `--local` |
| 2 | Write the workload configuration, prepare the disks, and write the boot configuration last | The same |
| 3 | Start the supervisor so that it doesn't end with its parent | The same |
| 4 | Take over the lock, and open the control socket | Supervisor |
| 5 | Make the certificates and keys for the guest connection, and write the guest's part into the files that it boots from | Supervisor |
| 6 | Start the proxy with a memory limit, and send it the keys for this boot through the pipe | Supervisor |
| 7 | Give up all rights and tell the supervisor. On macOS and Windows, the proxy tests the result first (proposed) | Proxy |
| 8 | Get a certificate through the worker, and open the supervisor connection. [Local workloads](#local-workloads) have no certificate, and need the server for an agent's model requests | Supervisor |
| 9 | Give up the rights that the supervisor doesn't need | Supervisor |
| 10 | Boot the virtual machine | Supervisor |
| 11 | Accept the guest's connection, and start copying | Supervisor |

- **Code from the guest can't run before step 10.** If the proxy can't lock itself in, the virtual machine doesn't start. A weaker mode doesn't exist.
- **Keys go through the pipe,** never through arguments or the environment, because other processes can read those.
- **The control socket opens before the boot,** so that a destroy works during the boot too.
- **Step 9 can't come earlier on macOS.** There, a child of a supervisor that's already in its sandbox crashes.
- **A failed step ends the supervisor,** and what it had started. The worker reports the step.
- **After the boot, the guest has 30 seconds** to introduce itself.
- **A warm virtual machine boots before it has a workload** (proposed). Its workload configuration has a size and a set of container images, but no spec, and its supervisor waits. When the worker takes it for a workload, it sends the ID and the spec through the control socket. The supervisor does step 8 then, and the worker prepares the disks for it to attach.
- **A later instance of a workload starts the same way,** with a new supervisor and the same lasting disks (proposed). If it fails before the main process ran, the supervisor writes a [record](#end) with the reason. The workload then [tries again](instances.md#starting-and-stopping).

**Step 3 depends on the system,** because each has its own way to end the children of a stopped service:

| System | How the supervisor stays |
| --- | --- |
| Linux | It gets a [transient systemd unit](https://www.freedesktop.org/software/systemd/man/latest/systemd-run.html) of its own, with `Delegate=yes`, `OOMPolicy=continue`, and limits on memory and tasks. In it, the supervisor, the proxy, and the hypervisor each have a cgroup |
| macOS | It runs in a session of its own (proposed), as a child of the worker. It doesn't need a `launchd` job of its own |
| Windows | A short-lived program starts it and exits |

**A supervisor inside the worker's own service doesn't survive.** In tests, stopping the worker's service on Linux ended 20 of 20 supervisors in it. With a unit for each supervisor, a new worker adopted 20 of 20. On Windows, the service manager also ended a supervisor that was a child of the worker. On macOS, 7 of 7 supervisors stayed when a test killed the worker.

**On macOS, `launchd` only ends what's in the job's own process group.** A trial stopped jobs with `launchctl bootout`, `launchctl kickstart -k`, `SIGTERM`, and `SIGKILL`. A test program in a session of its own kept running in 80 of 80 tries. In the job's group, it ended in 80 of 80. The jobs were LaunchAgents, and the trial watched for three seconds after each stop. A supervisor with a virtual machine still has to [pass the same test](#tests-that-have-to-pass).

## End

A supervisor ends with its virtual machine. During a planned end, it first has the guest save its files and writes a record (proposed):

1. The proxy reports that the last main container has ended permanently. A `stop`, a `delete`, or an expired time limit also triggers the end.
2. The proxy has the guest end the sidecars. Then the supervisor stores the rest of what the containers printed, the changes in the workspace, and [the output](input-output.md#when-afakt-collects-it).
3. After that, the proxy sends `shutdown`. The guest saves its disks, answers, and powers off.
4. For up to 1 second, the supervisor waits for the power-off. Then it destroys any remaining part of the virtual machine. If no answer came within the time limit, it destroys the machine right away.
5. The supervisor writes the **record of the end**. It has the [number of the instance](instances.md#counters), the outcome, the exit code of each main container, `disksVersion`, whether the guest confirmed the save, and whether this was a termination.
6. The supervisor tells the worker (and the server, if connected). Then it exits and lets go of the lock.

That record separates an instance that ended as planned from a [`Lost` one](instances.md#crashes). Everything that [`logs`, `diff`, or `wait`](container-init.md#operations-on-an-ended-workload) shows after the end comes from this folder. By then, the workload has no supervisor.

## Files

Each workload has a folder that only its user can open:

| File | Contents | Written by |
| --- | --- | --- |
| Lock file | Nothing. Whoever runs the workload has a lock on it | Worker, then supervisor |
| Workload configuration | The spec and the hypervisor, the control key, and whether a worker manages the workload (proposed) | Worker, before anything else |
| Boot configuration | What to boot: kernel, disks, image digest | Worker, as its last step |
| Worker run file | The highest [run of its worker](#adoption) that the supervisor has seen | Supervisor |
| Process file | The process ID and start time of the supervisor | Supervisor |
| State of the reconcile loop | Restart counts, delays, and the last known state of each container | Supervisor, with contents from the proxy |
| Journal of calls (proposed) | The ID of each open call, and the position in its output | Supervisor, with contents from the proxy |
| Quarantine flag | Whether the workload is in quarantine. See [Containment](containment.md) | Supervisor |
| Record of the end (proposed) | How the instance ended. See [End](#end) | Supervisor, as its last step |
| Changes and output (proposed) | The changes in the workspace as a patch, or without a repository [its files](../workspaces/contents.md#the-archive-of-the-files) as an archive. Also the output as an archive, both from the end of the instance. The host never unpacks or applies them | Supervisor, with contents from the guest |
| Logs | Output of main processes | Supervisor |
| Console log | Messages of the guest's boot and its services, with a size limit | Supervisor |

- **A boot configuration means that the preparation is complete.** The worker writes it under another name and renames it.
- **The hypervisor process can write to its disks only.** It can't open the other files. The control socket is outside the folder, and the hypervisor process can't open it either.
- **The worker doesn't trust any file that the hypervisor process can write.**
- **[Audit records](../audit/writing.md#from-a-supervisor-to-the-server) that the server hasn't confirmed yet aren't in this folder** (proposed). For each supervisor, the worker keeps a file in a folder of its own. A `delete` of the workload leaves the file alone until the server has everything in it.

## Control socket

The worker and the `afakt` command talk to the supervisor through the control socket. A request starts with the workload's control key. After a wrong key, the supervisor closes the connection without an answer. [Workload identity](identity.md) describes the key.

| Call | Effect |
| --- | --- |
| Apply | Take a new version of the spec for a change [in place](instances.md#effect-of-a-change) or for a launch. The loop works towards it |
| Claim (proposed) | Give a warm virtual machine the ID and the spec of its workload |
| Attach disks (proposed) | Attach disks that the worker has prepared, after a claim |
| Stop | [End](#end) the workload, and keep its folder |
| Stop, `kill`, or restart one container | Acts on that container only. The call has its name from the spec, not an ID from the guest |
| `pause` or `unpause` containers (proposed) | Freeze the processes of all containers or of one, or let them run on. The virtual machine isn't affected |
| `terminate` | The same as a stop, and record it as a termination, for a delete of the workload |
| Status, events | Read the state of all containers, or follow the changes as a stream |
| Statistics | The numbers for each container, which come from the guest, and those of the virtual machine, which the host measures |
| Change the lease | Set new time limits |
| `suspend` (proposed) | Save the memory for a [suspension](instances.md#idle-conversations), and end the machine |
| `snapshot` (proposed) | Copy the lasting disks for a [snapshot](snapshots.md#taking-one) |
| Adopt | Accept a new worker program, with a higher [run](#adoption) of the same worker |
| Open a stream | For a command, a file, or a port. The supervisor passes the bytes to the proxy |
| Destroy or pause the virtual machine | End or freeze it, without asking the guest |
| Quarantine, lift the quarantine | See [Containment](containment.md) |

**The format is JSON-RPC 2.0** (proposed). The guest connection and the supervisor connection use it too. A second format, such as gRPC, would only serve this one socket. A request doesn't specify a workload, because the socket belongs to one.

**Destroying or pausing the virtual machine, quarantine, and lease changes only exist here.** The supervisor's connection to the server isn't safe enough for them. The proxy reads what arrives there, and a guest that controls the proxy could drop or forge a request. For these, the server goes through the worker. If the worker is down, they have to wait until it's back, and until then the time limits bound the workload.

**A [suspension](instances.md#idle-conversations) saves the memory.** The guest writes everything to its disks and freezes their file systems, and the worker pauses the virtual machine and saves its memory. Its process then ends. The worker stores the disks once the memory goes.

**A resume starts a new supervisor.** Programs in the saved guest still accept the certificate authority of the boot. For that reason, the key of that authority and the key of the boot go into the encrypted file with the saved memory, and nowhere else. The new supervisor reads them once, and the worker deletes the file. Both keys give a reader nothing that the memory itself doesn't.

**A destroy doesn't wait for anyone.** The supervisor kills the hypervisor process and the proxy, and then answers. A guest, a proxy, or a boot in progress can't delay it.

**The command `afakt workload kill` is something else.** It acts on containers, through the guest. A hostile guest can ignore it. From the server, it comes over the supervisor connection (proposed), and `afakt` with `--local` uses the control socket. The calls in the table that destroy or pause the virtual machine don't ask the guest.

**The control socket must remain available,** because nobody can end a workload from outside without it. When accepting a connection fails, the supervisor logs the error and opens the socket again. If that fails too, it ends the workload. A prototype once stopped accepting and hid the error. A destroy and a quarantine then didn't get through.

## Virtual machine drivers

A **driver** is the part of the supervisor that knows one hypervisor. All drivers fit [one interface](https://github.com/tbhb-dev/afakt/blob/9a30ab0752cc8ea4f06ae0767517f1fcc9aa4410/internal/driver/hypervisor/hypervisor.go), so the rest of the supervisor is the same on each system.

| Part | What it does |
| --- | --- |
| `Name` | Returns `vz`, `cloud-hypervisor`, or `hcs` |
| `Start` | Starts a virtual machine from a kernel, an `initrd`, a command line, virtual CPUs, memory, and boot disks |
| `Guest` | Accepts the guest's connection. Each hypervisor delivers it in another way |
| `Destroy` | Returns when no part of the virtual machine remains |
| `Exited` | Reports one time that the machine has ended (with a status and a reason) |
| Check, later | Says what this host can do, and what's missing |
| Attach and detach, later | Add a disk to a running machine, or remove it. Attach returns how the guest identifies the disk, such as a serial number, a number on the controller, or a USB location. The guest gets that value and uses it without guessing |
| Pause, later | Freezes the machine without asking the guest |

Each later part is a small interface of its own, and comes with the first code that needs it. Saving memory comes with the first step that uses it. That step is a [suspension](instances.md#idle-conversations) or a [quarantine](containment.md). Continuing after a pause is for a resume or a [lifted quarantine](containment.md#lift-a-quarantine) (proposed).

**Nobody picks a hypervisor.** Each system has one, and only that system's build contains its driver:

- **The spec has no field for it,** and `create` and `run` have no flag. A workload that needs a specific hypervisor specifies that operating system.
- **There's no fallback.** If the hypervisor can't run, the start fails with `vmm-unavailable` and a list of what's missing.
- **The workload configuration has the name.** The supervisor runs that driver or fails.
- **A worker tells the server** the hypervisor's name, its version, and the isolation level, or what's missing, in its first message.
- **The workload's status records** the name, the version, the isolation level, and the digest of the kernel. They're set at boot and never change, and `view` shows them.
- **The next instance [may run on another hypervisor](storage.md#stored-copies)** and records its own. A [warm pool](lifecycle.md) has machines of one hypervisor only.

Where the code goes (proposed), below `internal/`:

| Package | Contents | Part of |
| --- | --- | --- |
| `app/supervisor` | The supervisor's loop, how it ends, which connections the guest gets, and the rule for the worker's run. The same on each system | `afakt-workload` |
| `driver/macos/vz`, `driver/linux/cloudhypervisor`, and `driver/windows/hcs` | One driver each, which compiles on its own system only, as [`go-layout-011`](../../../../../../rules/engineering/go/layout.yaml#go-layout-011) demands | `afakt-workload` |
| `driver/linux` | Beside the hypervisor's package, the launcher, Landlock, and the filter | `afakt-workload` |
| `adapter/supervisor` | The guest's sign-in, its only session, the start of its container, and the commands in it. The same on each system | `afakt-workload` |
| `adapter/control` | The control socket, its key, and the files of the workload's folder | Both sides |
| `adapter/outbound/supervisor`, `bootfiles`, and `cow` | Start and adopt a supervisor, download images, and copy disks | The worker, and `afakt` for `--local` |
| `bootstrap/workload` | The one place that picks the driver | `afakt-workload` |

## Unresponsive guest

**Silence doesn't end a session on the same computer.** A laptop sleeps, or a busy machine pauses the guest or its supervisor, and a lost session can cost the work in the workload. For this reason, the two ends don't send an HTTP/2 `PING`. A health check of a silent guest fails at its time limit, and commands wait. A hostile guest would answer a `PING` anyway, so a limit wouldn't protect the host. A worker on another computer needs such a limit, together with a way to connect again and continue. That isn't built.

The session is over when the connection breaks, a newer session takes its place before its control stream has opened, the guest breaks the protocol, or somebody stops the workload. After a break, the virtual machine keeps running:

1. The proxy fails nothing yet. Open calls wait.
2. Meanwhile, the guest agent dials again every 100 milliseconds, and programs in the containers run on.
3. Once it's back, it sends the boot ID of its kernel. That shows whether the guest rebooted.
4. If it's the same boot, the proxy repeats calls without an answer, and continues output where it stopped. Repeating is safe, because each call has an ID that the guest agent remembers.
5. Without a new session after 30 seconds, the instance is `Lost`, and the supervisor refuses new connections. It destroys the virtual machine 10 seconds later, or as soon as the guest has shut down (proposed).

The guest has a timer of 30 seconds too, the **watchdog**. If it can't reach the proxy for that long, it shuts itself down and saves its disks. The host's 10 extra seconds are for that. A longer grace period for the containers wouldn't fit in there, so `KILL` follows 1 second after `TERM` (proposed). The supervisor closes its end when the session is over, so both timers start at nearly the same time. The guest's timer only stops when the host has accepted its new session. While a quarantine has paused the machine, the host's timer stands still. [Containment](containment.md#lift-a-quarantine) describes what a pause does to it. After a clean shutdown, the files on the disks are in order, and people can still read them in another virtual machine.

| Special case | Result |
| --- | --- |
| The boot ID is new | The guest rebooted. The instance is `Lost` (proposed) |
| The guest agent crashed | s6 starts it again after about a second. In the first version, it has no key for the guest connection then, so it can't come back, and the instance is `Lost` after 30 seconds. [VM init](vm-init.md#guest-agent-crashes) has the details |
| The guest agent started three times in 10 minutes | The instance is `Lost` (proposed). In the first version, the first crash already ends it |
| The guest broke the protocol, or sent too much | The proxy closes the session. After three times in 10 minutes, the workload goes into quarantine |

**A guest agent that starts again has forgotten the IDs of earlier calls.** This only matters once it can keep its [key](identity.md#open-questions). Its first message says how often it has started since the boot (proposed). When that number has gone up, the proxy looks at each unanswered call:

- **Calls that are safe to repeat** go out again as new ones. Reading is one of them. Starting a container is another, because the guest agent finds the one that already runs.
- **A command** goes out again with its task ID. If the task exists, the guest agent connects to it and doesn't start a second one.
- **Changes to files, and Git commands that write,** fail with an error (proposed). A second try could repeat the change.

[VM control API](vm-control-api.md) lists the messages and their limits.

## Dead processes

| What died | What happens |
| --- | --- |
| **Proxy** | The supervisor destroys the virtual machine and reports the reason. The instance is `Lost`. In quarantine, it leaves the virtual machine paused |
| **Supervisor** | The virtual machine and the proxy have to end with it. The instance is `Lost` |
| **Hypervisor process** | The supervisor reports the reason and exits. The instance is `Lost`, unless this was a planned end. On Linux, it reads [`memory.events`](https://docs.kernel.org/admin-guide/cgroup-v2.html) to tell whether the kernel ended it for its memory use |
| **containerd** | s6 starts it again. The containers run on, and the guest agent connects to it again |
| **The first process of a container** | The kernel ends all other processes in that container. For a main process, that's the normal end, and the restart policy decides. For `catatonit`, the proxy starts the container again (proposed) |
| **Worker** | Nothing, for the workload. The next worker adopts it |
| **Server** | Nothing at first. The supervisor reconnects. Launches and new commands wait |

**A supervisor that doesn't answer within 1 second** counts as dead when the worker requests a destroy. The worker kills the supervisor, and the virtual machine ends with it. That's the last resort everywhere. It has to work on each system:

| System | How the virtual machine ends without its supervisor | Measured |
| --- | --- | --- |
| macOS | Apple's framework ends it | 8 ms |
| Linux | The kernel sends a [parent-death signal](https://man7.org/linux/man-pages/man2/PR_SET_PDEATHSIG.2const.html). The worker also stops the whole unit | 90 ms at most, in 40 tries |
| Windows, at first (planned) | Hyper-V ends the virtual machine [with its last handle](https://learn.microsoft.com/en-us/virtualization/api/hcs/schemareference) | 34 ms at most |
| Windows, later | The service that manages virtual machines notices the exit | Not built yet |

The proxy exits when its pipe closes. On Linux, a parent-death signal ends it as well (proposed). On macOS, a proxy under the guest's control could ignore the pipe and go on using its memory. The worker looks for such processes and kills them.

**A proxy crash and a quarantine can happen in the same moment.** One lock in the supervisor puts them in order. If the supervisor set the quarantine flag first, the virtual machine remains paused. If the crash is first, the supervisor destroys it, and tells the worker. Tests have shown a paused machine that outlasts its proxy on macOS only.

## Adoption

Workers starting up scan every workload folder on the host:

1. **The lock file.** If the worker can get the lock, the supervisor has ended. The [record of the end](#end) says how. With a record, the instance has ended, and the record says how (proposed). If there's no record, the worker kills remaining workload processes. A folder with the [marker](scheduling.md#restart-of-a-worker) for this instance, but no start time of the main process, ends the instance as `NotStarted`, and the workload may run elsewhere. With a start time but no exit status, the instance is `Lost`. Without the marker, the worker prepares the same instance again. It doesn't delete anything: disks and logs stay until somebody deletes the workload or [their time runs out](storage.md#deletion-by-age). Linux has one exception: a new supervisor needs a moment to take the lock. Checking the supervisor's systemd unit distinguishes the two cases, because an active unit means the instance is starting (proposed). A [suspended](instances.md#idle-conversations) instance also has no supervisor, but it hasn't ended. How its folder shows that isn't designed yet.
2. **The boot configuration.** If it's missing, nothing has booted yet. A workload from the server is then the worker's own to prepare again. With `--local`, an `afakt` command is still preparing the workload, and the worker leaves it alone.
3. **The adoption.** After reading the control key from the workload configuration, the worker connects and presents its **run**. That number goes up each time the worker program starts, and the worker's [reports](scheduling.md) have it too. The supervisor accepts a new worker program only with a higher run of the same worker, and writes the number to the worker run file.

From then on, the supervisor refuses calls with a lower run. Any old worker still running can't stop or change the workload. As [Workload lifecycle](lifecycle.md) explains, the database refuses its writes too.

**Open calls continue as well** (proposed). The supervisor keeps a journal with the ID of each open call and the position in its output. A new worker reads the journal and continues from there. Without one, it would have to guess whether the guest ever got a call.

**An update of afakt leaves running supervisors alone.** It replaces the programs on disk, and a running supervisor keeps its version until it ends. The next instance of the workload uses the new one. The calls on the control socket have a version number (proposed). It isn't the build, because each update would then cut the worker off from all running workloads. It only goes up when the calls change. If the numbers differ, the worker or `afakt` refuses the workload and says so. afakt doesn't translate between two versions. The workload runs on within its time limits, and the person deletes it and starts again. A `delete` doesn't need the calls: it ends the supervisor's process, and the virtual machine ends with it (proposed).

## Logs

| Output of | Place | Kept |
| --- | --- | --- |
| Main processes, with launches | On the host. Each run of a container starts a new file | Until some time after the termination |
| Commands from `exec` | In the guest, up to 16 MiB each | 10 minutes after the command ends, and at the latest until the next boot |
| The supervisor itself | On the host, in the user's folder for logs. On macOS, that's `~/Library/Logs/dev.afakt/` | Until a `delete`. The last 5 of failed starts stay |

- **The host keeps the logs of main processes,** because people read the output of a job after its virtual machine is gone. A guest also can't change what it has already sent.
- **The format** is that of [Kubernetes' container runtimes](https://kubernetes.io/docs/concepts/cluster-administration/logging/). Each line has a time, the stream, and a mark for partial lines before its text.
- **The supervisor rotates a file by size** and picks its name from the spec. The proxy only supplies the bytes. A file has at most 10 MiB, and a container has at most 5 of them (proposed), as in Kubernetes.
- **The path is `CONTAINER/ATTEMPT.log`** in the workload's folder (proposed). The attempt is 0 for the first run of the container, and goes up with each run after that. [Each instance](instances.md#output) has its own output.
- **`logs -p`** shows the log of the previous run, after a restart of the container.

Log text comes from the guest. A program that prints it to a terminal has to remove control characters.

## Local workloads

On macOS and Linux, `afakt` starts the supervisor directly for `--local`. Commands don't need a server, a worker, or a database.

**A local workload with a model profile on macOS needs the server.** Its model requests go through the large language model (LLM) gateway in `afakt server`. A person creates a secret for a provider there once, with `afakt secret create`. That's enough for all workloads. [Network credentials](network-credentials.md) describes the secrets. A server on the same computer gets the same [supervisor connection](network-egress.md#supervisor-connection) as one on another.

| Subject | With a server | With `--local` |
| --- | --- | --- |
| Who prepares and starts | The worker | `afakt`, in `create` or `run` |
| Who may use it | Policy on the server | Whoever can open the folder |
| Audit | The server's [audit log](../audit/index.md) | A log of events in the folder. It [doesn't prove anything](../audit/index.md#definition-of-an-audit-record), because the user can change it |
| Owner | A worker, which the supervisor knows by its [run](#adoption) | None. Any `afakt` of the same user |
| Time limits | The supervisor. The server, between instances (proposed) | The supervisor. Nobody, once the instance has ended |
| After a crash of the supervisor | The worker kills leftover processes and reports the instance as `Lost` | The next command with `--local` does the same |
| ID | From the server | From `afakt`, in the same format |
| Commands | All | All but `preview` and `editor` |

The folder is in the user's own data:

| System | Folder |
| --- | --- |
| macOS | `~/Library/Application Support/dev.afakt/`, with a folder for each workload in `state/` |
| Linux | `$XDG_DATA_HOME/afakt/workloads/` for disk templates, `$XDG_DATA_HOME/afakt/local/` for workload state, and `$XDG_STATE_HOME/afakt/` for logs |
| Windows | `afakt` in the user's folder for [local app data](https://learn.microsoft.com/en-us/windows/win32/shell/knownfolderid) |

The control socket and the supervisor's own log are in other folders. The pages for [macOS](macos-vmm.md#folders), [Linux](linux-vmm.md#folders), and [Windows](windows-vmm.md#folders) list them all.

**Both kinds can run on one host.** They have separate folders, and the workload configuration says whether a worker manages the workload. `--local` refuses the ID of a managed workload, and a worker ignores local ones (proposed). They share the memory and CPUs of the host, and nothing divides those between them.

**Only `delete` removes the folder of a dead workload** (proposed), and only after it has the lock itself. That way, two commands can't delete at once, and a workload that's still starting is safe. Until then, people can read its logs and disks.

**A later command takes the ID or the name.** `afakt` finds a `--name` by reading the specs in the folders of the local workloads (proposed).

## Tests that have to pass

- When a worker stops, every supervisor on the host runs on, in 10 of 10 tries on each system. On macOS, that includes a stop by `launchd`.
- When a supervisor hangs, the supervisor's virtual machine no longer exists within 5 seconds after a destroy, in 20 of 20 tries. A destroy during the boot works too.
- A worker that wasn't running when a command ended reports the instance as ended, with the right exit code.
- After 100 forced breaks of the guest connection, a container's log has each line once.
- A guest that opens and closes connections 1,500 times doesn't stop the supervisor on macOS.

## In the first iteration

The first iteration is `--local` on macOS and Linux. [How local workloads work](../../../../manual/explanation/workloads/index.md) describes it.

- **There's one process,** `afakt-workload`, with the hypervisor in it. It reads the guest's messages itself. The proxy comes later.
- **The control socket has four operations.** [The path of a command](command-path.md) lists them. `attach` accepts an optional `tty_size` for a main process with a terminal that starts with that call, and refuses it with `invalid_params` if the container has no terminal. If the caller disconnects, a main process with a terminal receives `HUP` instead of `TERM`, followed by `KILL` after 10 seconds.
- **The guest signs in to its supervisor once,** over the [connection of the design](vm-control-api.md#in-the-first-iteration). `internal/adapter/supervisor` has the supervisor's end, from the sign-in to the save of the disks. A test boots a real virtual machine with it on a Mac.
- **A stop during the boot** cancels it. Once the guest has signed in, the workload's command may run already. The supervisor then gives the boot 2 seconds to finish, because only a guest that's ready can save. Without a save, the caller hears that the stop is unsaved, and the disks stay.
- **A connection that breaks** ends the workload: the supervisor then stops the virtual machine, and the guest can't connect again. Silence alone doesn't break it. Commands wait then, and [a fault page](../../faults/guest-stops-answering.md) says what to do.
- **The time limits differ from the design.** The guest has 60 seconds to sign in after the boot, and then 20 seconds for its clock and its container. A save can take 10 seconds, and the guest then has 1 second to power off.
- **The output of a command only goes to its client.** Without a client, the guest discards it.
- **The workload's command ends the boot.** The supervisor writes the exit status to `exited`. It sends any remaining output and the status to the attached client before asking the guest to save its disks and stopping the virtual machine. There's no `start`.
- **When the supervisor has crashed,** `delete` removes what's left of the workload.
- **Linux, macOS, and Windows each have a driver.** The Linux and macOS drivers run local workloads. The pages for [Linux](linux-vmm.md#in-the-first-iteration) and [Windows](windows-vmm.md#in-the-first-iteration) say what theirs can do.
- **The code has older names.** The workload configuration and the boot configuration are one file, `spec`, and the lock file is `owner`.

## Open questions

- **What happens to the folder of a local workload whose supervisor crashed?** Recommendation: it stays until a `delete`, so that people can read the logs and the disks. The alternative is that the next `--local` command deletes it, which frees the space without asking.
- **Does the supervisor keep a journal of calls?** Recommendation: yes. Commands can then continue after a restart of the worker, and a quarantine keeps the journal as forensic data.
- **What does a worker compare when it adopts a supervisor?** After each update of afakt, the two come from different releases. Recommendation: the version number of the calls on the control socket. With the release itself, every update would cut the worker off from all running workloads.
- **How does `afakt-workload` get onto a host?** Recommendation: install it and its proxy beside `afakt`, from the same release. A copy inside `afakt` would need its own signature check.
- **When does afakt give up on a guest agent that crashes?** Recommendation: after the third start in 10 minutes. The host counts them from the guest agent's first message. In the first version, the first crash ends the workload. Nobody has measured that number.
- **What happens after a reboot of the guest?** Recommendation: the instance is `Lost`, and the host stops the virtual machine. afakt never reboots a guest itself.
- **How long do logs stay after a termination?** Recommendation: 7 days, which the worker's configuration can change. With `--local`, they go with the folder.
