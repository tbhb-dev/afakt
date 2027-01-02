---
type: Architecture
title: Supervision
description: The host processes behind a workload. Covers the supervisor and its proxy, their start and their end, the drivers for each hypervisor, an unresponsive guest, adoption after a restart, and logs.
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T12:30:00Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 3}
x-afakt-paths:
  - internal/adapter/inbound/temporalworker/
  - internal/bootstrap/worker/
x-afakt-relations:
  describes:
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/logs-command/workload-logs.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/workload-name.yaml
    - ../../../../../../requirements/ended-workload-files.yaml
    - ../../../../../../requirements/private-files.yaml
    - ../../../../../../requirements/standard-folders.yaml
    - ../../../../../../requirements/supervisor/computer-sleep.yaml
    - ../../../../../../requirements/supervisor/confined-reader.yaml
    - ../../../../../../requirements/supervisor/connection-comes-back.yaml
    - ../../../../../../requirements/supervisor/create-keeps-running.yaml
    - ../../../../../../requirements/supervisor/live-main-input.yaml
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

A hostile guest attacks the program that reads its messages first. For that reason, the supervisor has a child for that, the **workload proxy**, `afakt-workload-proxy`. The proxy reads the guest, and connects to sites with the credentials that the workload names. It's on the trusted side.

**Both processes come with the [first version](../../../rfcs/0019-workload-trust-boundary/steps.md#the-first-version) of RFC-0019, and the proxy's sandbox with a [later step](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps).** Each step is for Linux, macOS, and Windows, and can be on `main` for Linux and macOS while its Windows part is still open. On Windows, the new module tree starts both processes. The sandbox keeps files and programs from a proxy that has the network and the credentials of its own workload. Until then, a guest that takes over its proxy has the rights of the user's account. The supervisor already reads nothing from the guest, because the proxy starts and watches the containers on its orders. Today's `afakt-workload` has no proxy yet, as [In the first iteration](#in-the-first-iteration) says.

[Workload model](model.md) defines the other terms.

![The worker, of which each host has one, sends reports to the afakt server and gets reservations and stops in the answers. The worker connects to afakt-workload through the control socket. On the host, each instance has three processes: afakt-workload starts afakt-workload-proxy and passes it sockets and messages through a pipe. It also starts and stops the hypervisor process. That process runs the guest. The guest-proxy connection goes from the guest agent to the proxy, which also connects to the Internet. afakt-workload and the proxy each have a connection of their own to the server.](./supervision.d2)

## Processes

| Process | Number | What it does | What it can't do |
| --- | --- | --- | --- |
| Worker | One for each host | Gets reservations and stops in the answers to its reports. Downloads images and prepares disks for a supervisor and starts it, or adopts a running one | Read guest data |
| Supervisor | One for each instance | Starts and ends the virtual machine. Keeps the keys, the time limits, and the files. Gets the credentials from the server, and passes sockets to the proxy | Keep a credential. Start any program but the proxy, and the hypervisor process on Linux. Read a byte from the guest's connection |
| Proxy | One for each virtual machine | Reads everything from the guest. Runs the reconcile loop. Checks names, addresses, and rules, connects, and adds credentials | With its sandbox: open a file or start a program. That covers the control socket |
| Hypervisor process | One for each virtual machine | Runs the guest's CPUs and devices | Reach the files of other workloads |

On macOS and Windows, the hypervisor process is part of the system. On Linux, it's [`cloud-hypervisor`](https://www.cloudhypervisor.org/). [macOS](macos-vmm.md), [Linux](linux-vmm.md), and [Windows](windows-vmm.md) have the details, including how each system confines the processes.

### Supervisor and proxy

| Work | Process |
| --- | --- |
| Encryption and HTTP/2 on the guest-proxy connection, control messages, output of commands | Proxy |
| The model endpoint | Proxy |
| The reconcile loop: start order, restarts, probes, completion | Proxy, on the supervisor's orders. It sends the supervisor the output and the end of the main container |
| The key of the host certificate of the guest-proxy connection | Proxy, and the supervisor makes it. It's new for each boot, and useless for any other workload |
| Resolving names, checking the network rules, connecting, and adding credentials | Proxy |
| Getting the values of credentials from the server | Supervisor. It passes each one on to the proxy, which has it only in memory. The supervisor doesn't keep a copy |
| [Audit records](../audit/writing.md) of connections | The proxy gives the content. The supervisor numbers, stores, and sends each record |
| Starting, pausing, and destroying the virtual machine | Supervisor |
| The lease and the quarantine flag | Supervisor. A proxy under the guest's control can't extend its own life |
| Files: the highest run of its worker, the quarantine flag, logs, the state of the reconcile loop, and a journal of calls (proposed) | Supervisor. It picks the names and limits the sizes |

In the first version, the proxy adds one kind of credential, for GitHub's API, and passes model requests on. It also [looks up the names](network-egress.md#name-lookups) of the programs, at the name servers that the supervisor gives it. Network rules and more kinds come in [later steps](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps).

**The supervisor passes sockets on, and stays out of the traffic.** The proxy opens each connection to a site itself. From the supervisor, it gets three kinds of socket:

- **Of the guest-proxy connection.** The guest dials, and the supervisor accepts, because the socket belongs to the hypervisor's [driver](#virtual-machine-drivers).
- **Of the [proxy-server connection](../../../terms/proxy-server-connection.md).** The supervisor connects, and the proxy does the encryption, because in its sandbox it [can't look up the server's name](../../../rfcs/0019-workload-trust-boundary/processes.md#the-socket-of-the-proxy-server-connection). Today's `afakt-server` takes model requests on a Unix socket, which is a file.
- **Of a call on the [control socket](#control-socket),** such as `exec`. The supervisor checks the control key first.

The supervisor reads nothing from the first two. RFC-0019 has [how a socket gets there on each system](../../../rfcs/0019-workload-trust-boundary/processes.md#sockets-that-the-supervisor-passes-on). On Windows, the supervisor passes it with `WSADuplicateSocket`. A Hyper-V socket got there that way, without a sandbox.

**Each process has its own connection to the server.** Requests for credentials and the record of what a workspace started with go over the workload API with the supervisor's token. Over the same API, the supervisor also gets a token for models, which it gives the proxy alone with the server's address, and `afakt-workload-proxy-next` sends model requests there. Later, each has a token for one service, as [RFC-0023](../../../rfcs/0023-spiffe-identities/index.md) describes. Credentials, network rules, and audit records use the supervisor's [connection](network-egress.md#supervisor-server-connection). On the proxy's are model requests, signatures, name lookups, and the commands and ports that the server opens. Unlike the guest-proxy connection, these two get [HTTP/2 pings](../../../rfcs/0019-workload-trust-boundary/processes.md#connections-to-the-server). The proxy's connection to the workload API opens only when a request needs it, and the server ends it after 2 minutes without a request. A workload without requests doesn't connect, also after the server has started again. If the request that asked has given up before the socket arrives, the proxy still connects, and the server ends that connection after 10 seconds unless a request comes.

**The messages between the two processes** are a small, fixed set, and each has a size limit. The supervisor never takes a path or a command from them. Anything unknown ends the workload. The supervisor also [limits what the proxy can make it write](vm-hardening.md#supervisor).

**The second process costs memory.** [Trials of the three processes](../../../rfcs/0019-workload-trust-boundary/processes.md#trials-of-this-design) with real virtual machines measured what it adds for each workload:

| System | More memory for each workload |
| --- | --- |
| Linux | 12 to 15 MiB |
| macOS | About 11 MB |
| Windows | About 19 MiB, in its working set |

On Linux, speed and start time differed by no more than the noise. On Windows, the first command didn't come later. The Mac was too busy to say anything on speed. The limit is 20 MiB of resident memory (proposed). Nobody has measured CPU use across concurrent streams yet. A test with 100 streams has to do that before the design counts as proven.

**Why two processes, and not more?** The program that parses hostile bytes has to be apart from the program that controls the virtual machine. A crash or a hang then [stays in one of them](../../../rfcs/0019-workload-trust-boundary/compromised-proxy.md#two-processes), a flood can't delay the end, and the proxy can give up files and programs. Putting keys in a third process would add an interface and protect nothing new (the key set is small). A process that only sends wouldn't help either. The proxy connects by itself.

## Start

| Step | What happens | Who does it |
| --- | --- | --- |
| 1 | Create the workload's folder, and take the lock on its lock file | Worker |
| 2 | Write the workload configuration, prepare the disks, and write the boot configuration last | The same |
| 3 | Start the supervisor so that it doesn't end with its parent | The same |
| 4 | Take over the lock, and open the control socket | Supervisor |
| 5 | Make the certificate and key for the host's end of the guest-proxy connection, and write the two files that the guest checks it with into the files that it boots from | Supervisor |
| 6 | Start the proxy with a memory limit, and send it the keys for this boot through the pipe | Supervisor |
| 7 | Lock itself in its sandbox, and tell the supervisor. On macOS and Windows, the proxy tests the result first | Proxy |
| 8 | Open its own connection to the server. The proxy's socket comes when the proxy first has a request for the server | Supervisor |
| 9 | Give up the rights that the supervisor doesn't need | Supervisor |
| 10 | Request the values of the credentials, and pass them on to the proxy | Supervisor |
| 11 | Boot the virtual machine | Supervisor |
| 12 | Accept the guest's connection, and pass it to the proxy | Supervisor |

- **This is the order with the proxy's sandbox.** The first version has none, and [starts the machine first](../../../rfcs/0019-workload-trust-boundary/steps.md#order-of-the-start). The supervisor requests the values, accepts the guest's connection, and only then starts the proxy.
- **With the sandbox, code from the guest can't run before step 11.** If the proxy can't lock itself in, the virtual machine doesn't start. A weaker mode doesn't exist.
- **With [RFC-0023](../../../rfcs/0023-spiffe-identities/lifecycle.md#the-start-of-a-workload),** the server signs the workload's certificate. The files that the guest boots from have no secret for this connection.
- **Keys and values go through the pipe,** never through arguments or the environment, because other processes can read those.
- **The control socket opens before the boot,** so that a destroy works during the boot too.
- **Step 9 can't come earlier on macOS.** There, a child of a supervisor that's already in its sandbox crashes.
- **A failed step ends the supervisor,** and what it had started. The worker reports the step.
- **After the boot, the guest has 30 seconds** to introduce itself.
- **When the server asks for live standard input,** the worker saves that choice in the claim receipt. The supervisor starts the main process with [its standard input open](../../../../../../requirements/supervisor/live-main-input.yaml) for the session.
- **A warm virtual machine boots before it has a workload** (proposed). Its workload configuration has a size and a set of container images, but no spec, and its supervisor waits. When the worker takes it for a workload, it sends the ID and the spec through the control socket. The supervisor does steps 8 and 10 then, and the worker prepares the disks for it to attach.
- **A later instance of a workload starts the same way,** with a new supervisor and the same lasting disks (proposed). If it fails before the main process ran, the supervisor writes a [record](#end) with the reason. The workload then [tries again](instances.md#starting-and-stopping).

**Step 3 depends on the system,** because each has its own way to end the children of a stopped service:

| System | How the supervisor stays |
| --- | --- |
| Linux | It gets a [transient systemd unit](https://www.freedesktop.org/software/systemd/man/latest/systemd-run.html) of its own, with `Delegate=yes`, `OOMPolicy=continue`, and limits on memory and tasks. In it, the supervisor, the proxy, and the hypervisor each have a cgroup |
| macOS | It runs in a session of its own (proposed), as a child of the worker. It doesn't need a `launchd` job of its own |
| Windows | A short-lived program starts it and exits. The supervisor is outside the worker's job object |

**A supervisor inside the worker's own service doesn't survive.** In tests, stopping the worker's service on Linux ended 20 of 20 supervisors in it. With a unit for each supervisor, a new worker adopted 20 of 20. On Windows, the service manager also ended a supervisor that was a child of the worker. On macOS, 7 of 7 supervisors stayed when a test killed the worker.

**The later [trials of the three processes](../../../rfcs/0019-workload-trust-boundary/processes.md#end-of-a-process) showed the same.** On Linux, the supervisor and the proxy both ended with the worker in a control run without a unit of their own. On Windows, the worker has to start the supervisor outside its own job object, with `CREATE_BREAKAWAY_FROM_JOB`. Otherwise, the supervisor ends with the worker. A real service wasn't tried.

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
| Workload configuration | The spec, the hypervisor, and the control key | Worker, before anything else |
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

The worker talks to the supervisor through the control socket. A request starts with the workload's control key. After a wrong key, the supervisor closes the connection without an answer. [Workload identity](identity.md) describes the key.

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
| Open a stream | For a command, a file, or a port. The supervisor passes the caller's socket on to the proxy |
| Destroy or pause the virtual machine | End or freeze it, without asking the guest |
| Quarantine, lift the quarantine | See [Containment](containment.md) |

**The format is JSON-RPC 2.0** (proposed). The guest-proxy connection and the supervisor-server connection use it too. A second format, such as gRPC, would only serve this one socket. A request doesn't specify a workload, because the socket belongs to one.

**Destroying or pausing the virtual machine, quarantine, and lease changes only exist here,** because they have to work while the proxy hangs or a connection is down. For these, the server goes through the worker. If the worker is down, they have to wait until it's back, and until then the time limits bound the workload.

**A [suspension](instances.md#idle-conversations) saves the memory.** The guest writes everything to its disks and freezes their file systems, and the worker pauses the virtual machine and saves its memory. Its process then ends. The worker stores the disks once the memory goes.

**A resume starts a new supervisor,** which requests each value of a credential again. Programs in the saved guest still accept the certificate authority of the boot. For that reason, the key of that authority goes into the encrypted file with the saved memory, and nowhere else. The new supervisor reads it once, and the worker deletes the file. A value of a credential never goes into the file. A reader gets nothing from the key that the memory itself doesn't give.

**A destroy doesn't wait for anyone.** The supervisor kills the hypervisor process and the proxy, and then answers. A guest, a proxy, or a boot in progress can't delay it.

**The command `afakt workload kill` is something else.** It acts on containers, through the guest. A hostile guest can ignore it. From the server, it comes over the [proxy-server connection](../../../terms/proxy-server-connection.md) (proposed). The calls in the table that destroy or pause the virtual machine don't ask the guest.

**The control socket must remain available,** because nobody can end a workload from outside without it. When accepting a connection fails, the supervisor logs the error and opens the socket again. If that fails too, it ends the workload. A prototype once stopped accepting and hid the error. A destroy and a quarantine then didn't get through.

## Virtual machine drivers

A **driver** is the part of the supervisor that knows one hypervisor. All drivers fit [one interface](https://github.com/tbhb-dev/afakt/blob/9a30ab0752cc8ea4f06ae0767517f1fcc9aa4410/internal/driver/hypervisor/hypervisor.go), so the rest of the supervisor is the same on each system.

| Part | What it does |
| --- | --- |
| `Name` | Returns `vz`, `cloud-hypervisor`, or `hcs` |
| `Start` | Starts a virtual machine from a kernel, an `initrd`, a command line, virtual CPUs, memory, and boot disks |
| `Guest` | Accepts the guest's connection, which the supervisor passes to the proxy. Each hypervisor delivers it in another way |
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
- **The instance's status records** the hypervisor's name, its version, the isolation level, and the digest of the kernel for that boot. `view` shows them.
- **The next instance [may run on another hypervisor](storage.md#stored-copies)** and records its own. A [warm pool](lifecycle.md) has machines of one hypervisor only.

Where the code goes (proposed), below `internal/`:

| Package | Contents | Part of |
| --- | --- | --- |
| `app/supervisor` | The supervisor's loop, how it ends, which connections the guest gets, and the rule for the worker's run. The same on each system | `afakt-workload` |
| `driver/macos/vz`, `driver/linux/cloudhypervisor`, and `driver/windows/hcs` | One driver each, which compiles on its own system only, as [`go-layout-011`](../../../../../../rules/engineering/go/layout.yaml#go-layout-011) demands | `afakt-workload` |
| `driver/linux` | Beside the hypervisor's package, the launcher, Landlock, and the filter | `afakt-workload` |
| `adapter/supervisor` | The guest's sign-in, its only session, the start of its container, and the commands in it. The same on each system | `afakt-workload` |
| `adapter/control` | The control socket, its key, and the files of the workload's folder | Both sides |
| `adapter/outbound/supervisor`, `bootfiles`, and `cow` | Start and adopt a supervisor, download images, and copy disks | The worker |
| `bootstrap/workload` | The one place that picks the driver | `afakt-workload` |

## Unresponsive guest

**Silence doesn't end a session on the same computer.** A laptop sleeps, or a busy machine pauses the guest or its supervisor, and a lost session can cost the work in the workload. For this reason, the two ends don't send an HTTP/2 `PING`. A health check of a silent guest fails at its time limit, and commands wait. A hostile guest would answer a `PING` anyway, so a limit wouldn't protect the host. A worker on another computer needs such a limit, together with a way to connect again and continue. That isn't built.

The session is over when the connection breaks, a newer session takes its place before its control stream has opened, the guest breaks the protocol, or somebody stops the workload.

**In the first version, a broken connection ends the instance,** because a guest signs in once for each boot. The step for [a second session](../../../rfcs/0019-workload-trust-boundary/processes.md#a-broken-guest-proxy-connection) changes that. The virtual machine then keeps running after a break, and the supervisor accepts connections again. If the proxy ended, a new one starts, and gets its values from the server again:

1. A proxy that's still there fails nothing yet. Open calls wait.
2. Meanwhile, the guest agent dials again every 100 milliseconds, and programs in the containers run on.
3. Once it's back, it sends the boot ID of its kernel. That shows whether the guest rebooted.
4. If it's the same boot, the proxy repeats calls without an answer, and continues output where it stopped. Repeating is safe, because each call has an ID that the guest agent remembers.
5. Without a new session after 30 seconds, the instance is `Lost`, and the supervisor refuses new connections. It destroys the virtual machine 10 seconds later, or as soon as the guest has shut down (proposed).

**The guest has to change for this too.** In a trial on macOS, it powered itself off about 50 milliseconds after its connection ended.

The guest has a timer of 30 seconds too, the **watchdog**. If it can't reach the proxy for that long, it shuts itself down and saves its disks. The host's 10 extra seconds are for that. A longer grace period for the containers wouldn't fit in there, so `KILL` follows 1 second after `TERM` (proposed). The host closes its end when the session is over, so both timers start at nearly the same time. The guest's timer only stops when the host has accepted its new session. While a quarantine has paused the machine, the host's timer stands still. [Containment](containment.md#lift-a-quarantine) describes what a pause does to it. After a clean shutdown, the files on the disks are in order, and people can still read them in another virtual machine.

| Special case | Result |
| --- | --- |
| The boot ID is new | The guest rebooted. The instance is `Lost` (proposed) |
| The guest agent crashed | s6 starts it again after about a second. In the first version, it has no key for the guest-supervisor connection then, so it can't come back, and the instance is `Lost` after 30 seconds. [VM init](vm-init.md#guest-agent-crashes) has the details |
| The guest agent started three times in 10 minutes | The instance is `Lost` (proposed). In the first version, the first crash already ends it |
| The guest broke the protocol, or sent too much | The proxy closes the session. After three times in 10 minutes, the workload goes into quarantine |

**A guest agent that starts again has forgotten the IDs of earlier calls.** This only matters once it can connect again, and a guest signs in once for each boot today. Its first message says how often it has started since the boot (proposed). When that number has gone up, the proxy looks at each unanswered call:

- **Calls that are safe to repeat** go out again as new ones. Reading is one of them. Starting a container is another, because the guest agent finds the one that already runs.
- **A command** goes out again with its task ID. If the task exists, the guest agent connects to it and doesn't start a second one.
- **Changes to files, and Git commands that write,** fail with an error (proposed). A second try could repeat the change.

[VM control API](vm-control-api.md) lists the messages and their limits.

## Dead processes

| What died | What happens |
| --- | --- |
| **Proxy** | Its connections end with it, and its copy of each value. The supervisor destroys the virtual machine and reports the reason. The instance is `Lost`. In quarantine, it leaves the virtual machine paused. With a [second session](#unresponsive-guest), a new proxy can take over |
| **Supervisor** | The virtual machine and the proxy have to end with it. The instance is `Lost` |
| **Hypervisor process** | The proxy stays when the guest's connection ends, and the supervisor [ends it afterward](../../../rfcs/0019-workload-trust-boundary/processes.md#the-end-of-the-virtual-machine). The supervisor reports the reason and exits. The instance is `Lost`, unless this was a planned end. On Linux, it reads [`memory.events`](https://docs.kernel.org/admin-guide/cgroup-v2.html) to tell whether the kernel ended it for its memory use |
| **containerd** | s6 starts it again. The containers run on, and the guest agent connects to it again |
| **The first process of a container** | The kernel ends all other processes in that container. For a main process, that's the normal end, and the restart policy decides. For `catatonit`, the proxy starts the container again (proposed) |
| **Worker** | Nothing, for the workload. The next worker adopts it |
| **Server** | The containers run on. Model requests and signatures fail. Once the server can renew and withdraw values, requests with a credential [go on for a limited time](../../../rfcs/0019-workload-trust-boundary/credentials.md#while-the-server-is-away). The supervisor dials both connections again. Launches and new commands wait |

**A lost connection to the guest may come from the machine's end.** The new module tree's supervisor waits up to 1 second for the hypervisor's exit before it blames the connection.

**A supervisor that doesn't answer within 1 second** counts as dead when the worker requests a destroy. The worker kills the supervisor, and the virtual machine ends with it. That's the last resort everywhere. It has to work on each system:

| System | How the virtual machine ends without its supervisor | Measured |
| --- | --- | --- |
| macOS | Apple's framework ends it | 8 ms |
| Linux | The kernel sends a [parent-death signal](https://man7.org/linux/man-pages/man2/PR_SET_PDEATHSIG.2const.html). The worker also stops the whole unit | 90 ms at most, in 40 tries |
| Windows, at first (planned) | Hyper-V ends the virtual machine [with its last handle](https://learn.microsoft.com/en-us/virtualization/api/hcs/schemareference) | 34 ms at most |
| Windows, later | The service that manages virtual machines notices the exit | Not built yet |

The proxy exits when its pipe closes. On Linux, a parent-death signal ends it as well, and on Windows the job object does. On macOS, a proxy under the guest's control could ignore the pipe. It would still have its memory and credentials, with a network to use them. The worker looks for such processes and kills them.

**Nobody notices a proxy that hangs until it doesn't answer an order.** That's a known gap. On macOS, such a proxy also runs on after its supervisor until the worker kills it, so the worker has to know the proxy's process ID.

**A proxy crash and a quarantine can happen in the same moment.** One lock in the supervisor puts them in order. If the supervisor set the quarantine flag first, the virtual machine remains paused. If the crash is first, the supervisor destroys it, and tells the worker. A quarantine [kills the proxy](containment.md#quarantine) itself, so a machine that it keeps paused has to outlast its proxy. Tests have shown that on macOS only.

## Adoption

Workers starting up scan every workload folder on the host:

1. **The lock file.** If the worker can get the lock, the supervisor has ended. The [record of the end](#end) says how. With a record, the instance has ended, and the record says how (proposed). If there's no record, the worker kills remaining workload processes. A folder with the [marker](scheduling.md#restart-of-a-worker) for this instance, but no start time of the main process, reports `NotStarted` only if the worker can prove the command never ran. Otherwise, it reports `Lost`. With a start time but no exit status, the instance is `Lost`. Without the marker, the worker prepares the same instance again. It doesn't delete anything: disks and logs stay until somebody deletes the workload or [their time runs out](storage.md#deletion-by-age). Before the worker removes the folder of a dead workload, whether for `delete` or when its retention time runs out, it takes the lock on the folder first. That way, two removals can't run at once, and a workload that's still starting is safe. Linux has one exception: a new supervisor needs a moment to take the lock. Checking the supervisor's systemd unit distinguishes the two cases, because an active unit means the instance is starting (proposed). A [suspended](instances.md#idle-conversations) instance also has no supervisor, but it hasn't ended. How its folder shows that isn't designed yet.
2. **The boot configuration.** If it's missing, nothing has booted yet, and the workload is the worker's own to prepare again.
3. **The adoption.** After reading the control key from the workload configuration, the worker connects and presents its **run**. That number goes up each time the worker program starts, and the worker's [reports](scheduling.md) have it too. The supervisor accepts a new worker program only with a higher run of the same worker, and writes the number to the worker run file.

From then on, the supervisor refuses calls with a lower run. Any old worker still running can't stop or change the workload. As [Workload lifecycle](lifecycle.md) explains, the database refuses its writes too.

**Open calls continue as well** (proposed). The supervisor keeps a journal with the ID of each open call and the position in its output. A new worker reads the journal and continues from there. Without one, it would have to guess whether the guest ever got a call.

**An update of afakt leaves running supervisors alone.** It replaces the programs on disk, and a running supervisor keeps its version until it ends. The next instance of the workload uses the new one. The calls on the control socket have a version number (proposed). It isn't the build, because each update would then cut the worker off from all running workloads. It only goes up when the calls change. If the numbers differ, the worker refuses the workload and says so. afakt doesn't translate between two versions. The workload runs on within its time limits, and the person deletes it and starts again. A `delete` doesn't need the calls: it ends the supervisor's process, and the virtual machine ends with it (proposed).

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

## Tests that have to pass

- When a worker stops, every supervisor on the host runs on, in 10 of 10 tries on each system. On macOS, that includes a stop by `launchd`.
- When a supervisor hangs, the supervisor's virtual machine no longer exists within 5 seconds after a destroy, in 20 of 20 tries. A destroy during the boot works too.
- A worker that wasn't running when a command ended reports the instance as ended, with the right exit code.
- With a second session, after 100 forced breaks of the guest-proxy connection, a container's log has each line once.
- A guest that opens and closes connections 1,500 times doesn't stop the supervisor on macOS.

## In the first iteration

On `main`, the first iteration is `--local` on macOS and Linux. [How local workloads work](../../../../manual/explanation/workloads/index.md) describes it.

- **There's one process,** `afakt-workload`, with the hypervisor in it. It reads the guest's messages itself. A proxy is in `afakt-workload-proxy-next`, which belongs to the [new tree of RFC-0018](../../../rfcs/0018-module-layout/index.md). That tree isn't the one in use yet.
- **In the new tree, a supervisor ends a workload from the server at its deadline or time to live,** without a call from its worker. The main process gets `TERM`, and `KILL` 10 seconds later if it still runs. The supervisor then saves the disks.
- **In the new tree, a workload from the server keeps running when its worker stops,** and the next run of the worker [adopts it](#adoption). On Linux, the supervisor starts in a transient systemd scope, with `Delegate=yes` and `OOMPolicy=continue`, but without limits of its own on memory and tasks. On macOS, a session of its own is enough. On Windows, it leaves the worker's job object. There's no journal of calls, and the calls on the control socket have no version number. A Linux worker that can't make such a scope or a Windows worker without permission to break away from its job object [refuses the workload](../../faults/worker-without-user-manager.md).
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

- **Does the supervisor keep a journal of calls?** Recommendation: yes. Commands can then continue after a restart of the worker, and a quarantine keeps the journal as forensic data.
- **What does a worker compare when it adopts a supervisor?** After each update of afakt, the two come from different releases. Recommendation: the version number of the calls on the control socket. With the release itself, every update would cut the worker off from all running workloads.
- **How does `afakt-workload` get onto a host?** Recommendation: install it and its proxy beside `afakt`, from the same release. A copy inside `afakt` would need its own signature check.
- **When does afakt give up on a guest agent that crashes?** Recommendation: after the third start in 10 minutes. The host counts them from the guest agent's first message. In the first version, the first crash ends the workload. Nobody has measured that number.
- **What happens after a reboot of the guest?** Recommendation: the instance is `Lost`, and the host stops the virtual machine. afakt never reboots a guest itself.
- **How long do logs stay after a termination?** Recommendation: 7 days, which the worker's configuration can change.
