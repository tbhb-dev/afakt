---
type: Architecture
title: Supervision
description: The host processes behind a workload. Covers the supervisor and its proxy, their start and their end, a guest that stops answering, adoption after a restart, logs, and local workloads.
x-afakt-id: 01mag7azrwe9q8ysz34z8nmzas
x-afakt-architecture-status: wip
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

# Supervision

Each workload has a process on the host that starts its virtual machine and stays with it until the end. This process is the **workload supervisor**, `afakt-workload`. It exists so that a workload doesn't depend on anything else on the host: a worker can restart or get an update while its workloads run on, and a crash of one supervisor ends one workload.

A hostile guest attacks the program that reads its messages first. For that reason, the supervisor doesn't read them. It has a child for that, the **workload proxy**, `afakt-workload-proxy`, which has nearly no rights on the host.

[Workload model](model.md) defines the other terms.

![The afakt server sends jobs to the worker, of which each host has one. The worker connects to afakt-workload through the control socket. For a local workload, the afakt command does that itself. On the host, each workload has three processes: afakt-workload starts afakt-workload-proxy and copies bytes to it, and starts and stops the hypervisor process. That process runs the guest. The guest agent's hop goes to afakt-workload as raw bytes. afakt-workload also has a link to the server.](./supervision.d2)

## Processes

| Process | Number | What it does | What it can't do |
| --- | --- | --- | --- |
| Worker | One for each host | Takes jobs from the server. Prepares images and disks for a supervisor and starts it, or adopts a running one | Read guest data |
| Supervisor | One for each workload | Starts and ends the virtual machine. Keeps the keys, the time limits, and the files. Makes all network connections | Parse guest data |
| Proxy | One for each workload | Reads everything from the guest. Runs the workload loop | Open a file, a socket, or a program |
| Hypervisor process | One for each virtual machine | Runs the guest's CPUs and devices | Reach the files of other workloads |

On macOS and Windows, the hypervisor process is part of the system. On Linux, it's [`cloud-hypervisor`](https://www.cloudhypervisor.org/). [macOS](macos-vmm.md), [Linux](linux-vmm.md), and [Windows](windows-vmm.md) have the details, including how each system confines the processes.

### Supervisor and proxy

| Work | Process |
| --- | --- |
| Encryption and HTTP/2 on the hop, control messages, output of commands | Proxy |
| The endpoint for model requests | Proxy |
| The workload loop: start order, restarts, probes, completion | Proxy |
| The key and the token of the hop | Proxy. They're new for each boot, and useless for any other workload |
| The certificate for the server, and the encrypted connection to it | Supervisor. The proxy exchanges HTTP/2 with it through a pipe |
| Resolving names, checking the network rules, and connecting | Supervisor |
| Starting, pausing, and destroying the virtual machine | Supervisor |
| The lease and the quarantine latch | Supervisor. A proxy under the guest's control can't extend its own life |
| Files: records, logs, the saved state of the loop, and a journal of calls (proposed) | Supervisor. It picks the names and limits the sizes |

**The supervisor copies bytes, and never hands over a socket.** The guest's connection and each network connection end in the supervisor. All that the proxy has is pipes. To open a connection, it sends the supervisor a name with a port and a protocol, and the supervisor checks the rules and connects. Passing the sockets themselves would be faster. In tests on Windows, though, a confined process could send such a socket elsewhere. On Linux, one gap in a filter was enough for the same. Copying also makes it simple to cut a workload off, because the supervisor only has to close its ends.

**The messages between them** are a small, fixed set, and each has a size limit. Anything else ends the workload.

**The second process takes 8 to 15 MiB of memory** for each workload. On Linux, uploads ran at 89 MiB/s in a test, compared to 98 MiB/s when one process did everything.

## Start

| Step | What happens | Who does it |
| --- | --- | --- |
| 1 | Create the workload's folder and take the owner lock | Worker, or `afakt` with `--local` |
| 2 | Write the launch record, prepare the disks, and write the boot record last | The same |
| 3 | Start the supervisor so that it doesn't end with its parent | The same |
| 4 | Take over the owner lock, and open the control socket | Supervisor |
| 5 | Make the hop token and the hop certificate, and write the guest's part into the files that it boots from | Supervisor |
| 6 | Start the proxy with a memory limit, and send it the keys for this boot through the pipe | Supervisor |
| 7 | Give up all rights and tell the supervisor. On macOS and Windows, the proxy tests the result first | Proxy |
| 8 | Get a certificate through the worker, and open the link to the server. [Local workloads](#local-workloads) have no certificate, and need the server for an agent's model requests | Supervisor |
| 9 | Give up the rights that the supervisor doesn't need | Supervisor |
| 10 | Boot the virtual machine | Supervisor |
| 11 | Accept the guest's connection, and start copying | Supervisor |

- **Code from the guest can't run before step 10.** If the proxy can't lock itself in, the virtual machine doesn't start. A weaker mode doesn't exist.
- **Keys go through the pipe,** never through arguments or the environment, because other processes can read those.
- **The control socket opens before the boot,** so that a destroy works during the boot too.
- **A failed step ends the supervisor,** and what it had started. The worker reports the step.
- **After the boot, the guest has 30 seconds** to introduce itself.
- **A warm virtual machine boots before it has a workload** (proposed). Its launch record has a size and no spec, and its supervisor waits. When the worker claims it for a workload, it sends the ID and the spec through the control socket. The supervisor does step 8 then, and the worker prepares the disks for it to attach.

**Step 3 depends on the system,** because each has its own way to end the children of a stopped service:

| System | How the supervisor stays |
| --- | --- |
| Linux | It gets a [transient systemd unit](https://www.freedesktop.org/software/systemd/man/latest/systemd-run.html) of its own, with `Delegate=yes`, `OOMPolicy=continue`, and limits on memory and tasks. In it, the supervisor, the proxy, and the hypervisor each have a cgroup |
| macOS | It runs in a session of its own (proposed). Nobody has tested yet what a stop by `launchd` does to it |
| Windows | A short-lived program starts it and exits |

## Files

Each workload has a folder that only its user can open:

| File | Contents | Written by |
| --- | --- | --- |
| Owner lock | Nothing. Whoever runs the workload holds a lock on it | Worker, then supervisor |
| Launch record | The spec and the hypervisor, the control key, and whether a worker manages the workload | Worker, before anything else |
| Boot record | What to boot: kernel, disks, image digest | Worker, as its last step |
| Fence | The current lease generation | Supervisor |
| Process file | The process ID and start time of the supervisor | Supervisor |
| Loop state | Restart counts, delays, and the last known state of each container | Supervisor, with contents from the proxy |
| Journal of calls (proposed) | The ID of each open call, and the position in its output | Supervisor, with contents from the proxy |
| Quarantine latch | Whether the workload is in quarantine. See [Containment](containment.md) | Supervisor |
| Logs | Output of main processes | Supervisor |

- **A boot record means that the preparation is complete.** The worker writes it under another name and renames it.
- **The hypervisor process can write to its disks only.** The records and the control socket are in a part that it can't open.

## Control socket

The worker and the `afakt` command talk to the supervisor through the control socket. A request starts with the workload's control key. After a wrong key, the supervisor closes the connection without an answer. [Workload identity](identity.md) describes the key.

| Call | Effect |
| --- | --- |
| Apply | Take a new version of the spec, for `start`, `restart`, or `update`. The loop works towards it |
| Claim (proposed) | Give a warm virtual machine the ID and the spec of its workload |
| Attach disks (proposed) | Attach disks that the worker has prepared, after a claim |
| Stop | Stop the containers. The virtual machine stays |
| Park (proposed) | Have the guest save and unmount its disks, then end the virtual machine. While a command runs, the supervisor refuses, unless this is a release |
| Release | Shut the guest down, then end the virtual machine |
| Status, events | Read the state of all containers, or follow the changes |
| Change the lease | Set new time limits |
| Adopt | Accept a new worker, with a higher lease generation |
| Open a stream | For a command, a file, or a port. The supervisor passes the bytes to the proxy |
| Destroy, pause | End or freeze the virtual machine, without asking the guest |
| Quarantine, release in place | See [Containment](containment.md) |

**Destroying, pausing, quarantine, and lease changes only exist here.** The supervisor's link to the server isn't safe enough for them. The proxy reads what arrives there, and a guest that controls the proxy could drop or forge a request. For these, the server goes through the worker. If the worker is down, they have to wait until it's back, and until then the time limits bound the workload.

**A destroy doesn't wait for anyone.** The supervisor kills the hypervisor process and the proxy, and then answers. A guest, a proxy, or a boot in progress can't delay it.

## Silent guest

Every 5 seconds, the proxy sends the guest an HTTP/2 `PING`. After two missed answers, or as soon as the connection breaks, the session is over. The virtual machine keeps running.

1. The proxy fails nothing yet. Open calls wait.
2. Meanwhile, the guest agent dials again every 100 milliseconds, and programs in the containers run on.
3. Once it's back, it sends the boot ID of its kernel. That shows whether the guest rebooted.
4. If it's the same boot, the proxy repeats calls without an answer, and continues output where it stopped. Repeating is safe, because each call has an ID that the guest agent remembers.
5. Without a new session after 30 seconds, the workload is `lost`, and the supervisor refuses new connections. It destroys the virtual machine 10 seconds later, or as soon as the guest has shut down (proposed).

The guest has a timer of 30 seconds too. If it can't reach the proxy for that long, it shuts itself down and saves its disks. The host's 10 extra seconds are for that. A longer grace period for the containers wouldn't fit in there, so `KILL` follows 1 second after `TERM` (proposed). The supervisor closes its end when the session is over, so both timers start at nearly the same time. After a clean shutdown, people can still read the files on the disks, in another virtual machine.

| Special case | Result |
| --- | --- |
| The boot ID is new | The guest rebooted. The workload is `lost` (proposed) |
| The guest agent crashed | s6 starts it again after about a second. For the host, that's a broken session. Tasks and their output go on. It can only come back if it still has the token for the hop. [Workload identity](identity.md) has that question |
| The guest agent started three times in 10 minutes | The workload is `lost` (proposed) |
| The guest broke the protocol, or sent too much | The proxy closes the session. After three times in 10 minutes, the workload goes into quarantine |

**A guest agent that starts again has forgotten the IDs of earlier calls.** Its first message says how often it has started since the boot (proposed). When that number has gone up, the proxy looks at each unanswered call:

- **Calls that are safe to repeat** go out again as new ones. Reading is one of them. Starting a container is another, because the guest agent finds the one that already runs.
- **A command** goes out again with its task ID. If the task exists, the guest agent connects to it and doesn't start a second one.
- **Changes to files, and Git commands that write,** fail with an error (proposed). A second try could repeat the change.

[Control API](vm-control-api.md) lists the messages and their limits.

## Dead processes

| What died | What happens |
| --- | --- |
| **Proxy** | The supervisor destroys the virtual machine and reports the reason. The workload is `lost`. In quarantine, it leaves the virtual machine paused |
| **Supervisor** | The virtual machine and the proxy have to end with it. The workload is `lost` |
| **Hypervisor process** | The supervisor reports the reason and exits. The workload is `lost`, unless this was a release. On Linux, it reads [`memory.events`](https://docs.kernel.org/admin-guide/cgroup-v2.html) to tell whether the kernel ended it for its memory use |
| **containerd** | s6 starts it again. The containers run on, and the guest agent connects to it again |
| **`afakt-container-init`** | The kernel ends all processes in that container. A launch in it ends as `lost`. The proxy starts a holding container again, and for others, the restart policy decides (proposed) |
| **Worker** | Nothing, for the workload. The next worker adopts it |
| **Server** | Nothing at first. The supervisor connects again. Launches and new commands wait |

**A supervisor that doesn't answer within 1 second** counts as dead when the worker requests a destroy. The worker kills it, and the virtual machine goes with it. That's the last resort everywhere, and it has to work on each system:

| System | How the virtual machine ends without its supervisor | Measured |
| --- | --- | --- |
| macOS | Apple's framework ends it | 8 ms |
| Linux | The kernel sends a [parent-death signal](https://man7.org/linux/man-pages/man2/PR_SET_PDEATHSIG.2const.html). The worker also stops the whole unit | 90 ms at most, in 40 tries |
| Windows, at first (planned) | Hyper-V ends the virtual machine [with its last handle](https://learn.microsoft.com/en-us/virtualization/api/hcs/schemareference) | 34 ms at most |
| Windows, later | The service that manages virtual machines notices the exit | Not built yet |

The proxy exits when its pipe closes. On Linux, a parent-death signal ends it as well (proposed). On macOS, a proxy under the guest's control could ignore the pipe and go on using its memory. The worker looks for such processes and kills them.

**A proxy crash and a quarantine can happen in the same moment.** One lock in the supervisor puts them in order. If the latch is first, the virtual machine remains paused. If the crash is first, the supervisor destroys it. Tests have shown a paused machine that outlasts its proxy on macOS only.

## Adoption

A worker that starts looks through the folders of all workloads on its host:

1. **The owner lock.** If the worker can get it, the supervisor has ended. The worker kills what's left of the workload's processes and reports it as `lost`. It doesn't delete anything: the disks and logs stay until somebody deletes the workload. Linux has one exception: a new supervisor needs a moment to take the lock. To tell the two apart, the worker looks at the supervisor's systemd unit. An active unit means that the workload is starting (proposed).
2. **The boot record.** While it's missing, another process is still preparing the workload, and the worker leaves it alone.
3. **The adoption.** The worker reads the control key from the launch record, connects, and presents the new lease generation. The supervisor writes that to the fence.

From then on, the supervisor refuses calls with a lower generation. An old worker that still runs can't stop or change the workload. The database refuses its writes too, as [Workload lifecycle](lifecycle.md) explains.

**Open calls continue as well** (proposed). The supervisor keeps a journal with the ID of each open call and the position in its output. A new worker reads the journal and continues from there. Without one, it would have to guess whether the guest ever got a call.

**An update of afakt leaves running supervisors alone.** It replaces the programs on disk, and a running supervisor keeps its version until its workload ends. For that reason, a worker has to understand supervisors of the release before it.

## Logs

| Output of | Place | Kept |
| --- | --- | --- |
| Main processes | On the host. Each restart of a container starts a new file | Until some time after the release |
| Commands and launches | In the guest, up to 16 MiB each | 10 minutes after the command ends |
| The supervisor itself | On the host, in the workload's folder | With the folder |

- **The host keeps the logs of main processes,** because people read the output of a job after its virtual machine is gone. A guest also can't change what it has already sent.
- **The format** is that of [Kubernetes' container runtimes](https://kubernetes.io/docs/concepts/cluster-administration/logging/). Each line has a time, the stream, and a mark for partial lines before its text.
- **The supervisor rotates a file by size** and picks its name from the spec. The proxy only supplies the bytes.
- **`logs -p`** shows the log of the previous run, after a restart.

Log text comes from the guest. A program that prints it to a terminal has to remove control characters.

## Local workloads

With `--local`, `afakt` starts the same supervisor directly. Commands don't need a server, a worker, or a database.

**An agent in a local workload needs the server, but no worker.** Its model requests go through the gateway for large language models in `afakt server`. A person signs in to a provider there once, with `afakt secret create`. That's enough for all workloads. The supervisor connects to a server on the same computer through a Unix socket (proposed).

| Subject | With a server | With `--local` |
| --- | --- | --- |
| Who prepares and starts | The worker | `afakt`, in `create` or `run` |
| Who may use it | Policy on the server | Whoever can open the folder |
| Audit | The server's audit log | A log of events in the folder |
| Owner | A worker with a lease generation | None. Any `afakt` of the same user |
| Time limits | The supervisor | The supervisor |
| After a crash | The worker kills leftover processes and reports `lost` | The next command with `--local` does the same |
| ID | From the server | From `afakt`, in the same format |
| Commands | All | All but `preview` and `editor` |

The folder is in the user's own data:

| System | Folder |
| --- | --- |
| macOS | `~/Library/Application Support/dev.afakt/` |
| Linux | `$XDG_DATA_HOME/afakt/` for disks, and `$XDG_STATE_HOME/afakt/` for logs |
| Windows | `afakt` in the user's folder for [local app data](https://learn.microsoft.com/en-us/windows/win32/shell/knownfolderid) |

**Both kinds can run on one host.** They have separate folders, and the launch record says whether a worker manages the workload. `--local` refuses the ID of a managed workload, and a worker ignores local ones. They share the memory and CPUs of the host, and nothing divides those between them.

**Only `delete` removes the folder of a dead workload,** and only after it has the owner lock itself. That way, two commands can't delete at once, and a workload that's still starting is safe.

## In the first iteration

The first iteration is `--local`. It starts on macOS, and Linux and Windows follow. [How local workloads work](../../../../explanation/workloads/index.md) describes it.

- **There's one process,** `afakt-workload`, with the hypervisor in it. It reads the guest's messages itself. The proxy comes later.
- **The control socket has four operations.** [The path of a command](command-path.md) lists them.
- **A guest that's silent for 5 seconds** loses its connection, and the supervisor then stops the virtual machine (tbhb-dev/afakt#627). The guest can't connect again.
- **The host doesn't store logs.** Output stays in the guest.
- **When the supervisor has crashed,** `delete` removes what's left of the workload.
- **Windows has no code yet.** At first, afakt is going to need the user's account in the Hyper-V Administrators group. That group [controls Hyper-V](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/understand-security-groups), with every virtual machine on the computer. A service with fewer rights for the user replaces this later.

## Open questions

- **Does the supervisor keep a journal of calls?** Recommendation: yes. Commands can then continue after a restart of the worker, and a quarantine keeps the journal as evidence.
- **How does `afakt-workload` get onto a host?** Recommendation: install it and its proxy beside `afakt`, from the same release. A copy inside `afakt` would need its own signature check.
- **When does afakt give up on a guest agent that crashes?** Recommendation: after the third start in 10 minutes. The host counts them from the guest agent's first message. Nobody has measured that number.
- **What happens after a reboot of the guest?** Recommendation: the workload is `lost`, and the host stops the virtual machine. afakt never reboots a guest itself.
- **How long do logs stay after a release?** Recommendation: 7 days, which the worker's configuration can change. With `--local`, they go with the folder.
- **Does a session of its own protect the supervisor on macOS from `launchd`?** If the test fails, each supervisor becomes a `launchd` job.
