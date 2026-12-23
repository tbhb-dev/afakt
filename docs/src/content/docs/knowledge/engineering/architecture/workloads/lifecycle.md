---
type: Architecture
title: Workload lifecycle
description: The states of a workload, the commands and events that move it between them, how its lease ends it, how parking keeps its files, and what each step keeps or drops.
x-afakt-id: 01mag7azrse4ra5pqpesrtrr8e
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

# Workload lifecycle

A workload exists for as long as its virtual machine. This page follows it from `create` to its release, and lists the states on the way, what moves it from one to the next, and which files are left afterwards. [Workload model](model.md) defines the terms.

Most of the design follows from these rules:

- **A virtual machine never comes back.** Once it stops, its workload has ended, and a later one gets a new ID. That way, an ID always refers to the same machine with the same files.
- **Files can stay without a machine.** The workspace is a resource of its own. Parking saves it and frees the memory, and a new workload continues with it.

## States

![A workload starts in provisioning. create moves it to created, and a launch moves it straight to busy. Resuming without a launch moves it to idle. start moves it from created or exited to idle. A launch moves it from idle to busy and back. It gets to exited from idle or busy, by a stop or because its main processes ended. From created, idle, busy, and exited, a release moves it to releasing, and then to released. A park does the same from idle.](./lifecycle.d2)

| State | Meaning | What runs |
| --- | --- | --- |
| `provisioning` | A worker has the workload, and prepares its virtual machine and its workspace | The virtual machine, after a while |
| `created` | All containers exist. Their main processes haven't started | The virtual machine and the add-ons |
| `idle` | Started, and free for a launch | The containers |
| `busy` | Started, and a launch holds it | The containers and the launch |
| `exited` | The main processes have ended and don't start again | The virtual machine and the add-ons |
| `releasing` | A release or a park is under way | Less and less |
| `released` | Ended as planned. Final | Nothing |
| `quarantined` | Cut off, because an attacker may control it (proposed). See [Containment](containment.md) | Nothing. afakt has paused the virtual machine |
| `lost` | Ended without a plan. Final | Nothing |

- **`idle` doesn't mean that nothing happens.** An app that serves requests is `idle` too, because the state only says whether a launch can claim the workload. The command line shows `idle` and `busy` as `running`.
- **Any state except `released` can turn into `lost`,** and all but these two into `quarantined`. The diagram leaves both states out.
- **`quarantined` ends in one of two ways.** When afakt destroys the virtual machine, the workload is `lost`, with the reason `quarantined`. When an operator accepts the risk and releases it in place, it returns to its earlier state. Without its launch, a `busy` one becomes `idle`.
- **`provisioning` can go to `releasing` too,** when somebody deletes the workload or a step fails.
- **A failed park goes from `releasing` back to `idle`.** The files are still in the virtual machine, and the worker tries again later.

`exited` also has an outcome:

| Outcome | Cause |
| --- | --- |
| `succeeded` | All main containers ended with exit code 0 |
| `failed` | One of them ended with another code, a plain init container failed, or the active deadline passed. For the deadline, the reason is `deadline-exceeded` |
| `stopped` | Somebody used `stop` |

### Changing the state

The state is a column of the workload's record. Each change is an update that also checks the old state, and of two processes that try at once, only one succeeds. A launch, for one, claims its workload with this statement:

```sql
UPDATE workloads SET state = 'busy', updated_at = now()
WHERE id = ? AND state = 'idle'
```

If the update doesn't match a row, the workload isn't free, and the launch gets the error `workload-busy`. A transaction that touches a workload and its launches updates the workload first. With the same order everywhere, two of them can't block each other. For each workload, the database allows one live launch.

## Create

`create` prepares everything and starts nothing.

| Step | What happens | Who does it |
| --- | --- | --- |
| 1 | Fill in the spec, check it against policy, and resolve image tags to digests | Server |
| 2 | Pick a worker. The workload is now `provisioning`, and its `ttl` starts to count | Server |
| 3 | Take a warm virtual machine of the right size, or boot one. See [Supervision](supervision.md#start) | Worker |
| 4 | Prepare the disks and attach them | Worker, then supervisor |
| 5 | Fill the workspace, and a new home disk from the image. See the next section | Guest agent |
| 6 | Wait for the add-ons to pass their checks | Proxy |
| 7 | Create the containers | Guest agent, when the proxy asks |

With `--local`, `afakt` takes the steps of the server and the worker.

The supervisor reports the end of step 7, and the server records the workload as `created`. It uses memory, although nothing of the spec runs yet. `create` prints the ID after step 2, and `--wait` makes it wait until step 7.

### Filling the workspace

The guest mounts the workspace and home disks. It fetches the commit, checks it out, and answers. After the answer it runs the repository's own setup script, called the bootstrap, and sends a report at the end.

| Limit | Value |
| --- | --- |
| Until the answer | 10 minutes, or up to 1 hour if the caller asks |
| Until the report | The limit of the bootstrap, and 5 minutes |

- **When this step fails or runs out of time, afakt destroys the virtual machine.** Nobody knows what's on its disks, so afakt never uses them again. Another try gets a new machine and empty disks.
- **A failed bootstrap alone doesn't count as a failure.** The report says so, and the workload goes on. A person or an agent can often repair the setup.

## Start

`start` works from `created` and from `exited`. It goes to the supervisor, and the proxy runs the workload loop, with the order from [Workload model](model.md). For each container, the proxy has the guest agent start it. Once the main containers run, the supervisor reports it and the state becomes `idle`.

- **Init containers run once for each virtual machine.** A second `start` skips the plain ones and starts the sidecars again.
- **Containers keep their files.** `start` after `stop` runs the main process again in the same container.
- **`start -c NAME`** starts one stopped container, if the init containers have run.

`run` is `create`, `start`, and `attach` in one command. It returns the exit code of the default container. The codes 125 to 127 stand for failures of afakt itself.

## Stop and pause

| Command | Effect | State afterwards |
| --- | --- | --- |
| `stop` | `TERM` to the main containers, then to the sidecars in reverse order. `KILL` for what's left after the grace period | `exited`, with outcome `stopped` |
| `stop -c NAME` | The same for one container | Unchanged while another main container runs |
| `restart` | `stop`, then `start` | `idle` |
| `kill` | A signal to all main processes and sidecars, `KILL` by default. The restart policy applies afterwards | Depends on the policy |
| `pause`, `unpause` | Freeze all processes in the containers, or let them go on | Unchanged. The condition `Paused` is true |

- **`stop` keeps the virtual machine.** The ID is still valid, and `start`, `logs`, `diff`, and `fs` work. Freeing the memory takes a `delete`.
- **`stop` refuses while a launch runs,** unless the caller adds `--allow-busy`. The launch then ends as cancelled.
- **The grace period** is `termination_grace` from the spec, 10 seconds by default, or `-t`. Neither can be more than 60 seconds (proposed).
- **`KILL` ends the whole container** through [`cgroup.kill`](https://docs.kernel.org/admin-guide/cgroup-v2.html), commands from `exec` included. A process can't escape it with a fork.
- **`pause` uses the [freezer](https://docs.kernel.org/admin-guide/cgroup-v2.html) of cgroups.** The guest agent keeps running, and so does the lease. `exec` into a paused container fails with `container-paused`. Pausing the virtual machine itself is a different thing, and only [containment](containment.md) does it.

All these commands go through the guest, and a hostile guest can ignore them. `delete` works without the guest's help.

## Exit

When a main process ends, the restart policy either runs it again or doesn't. A job completes once that has happened to its last main container:

1. The sidecars get `TERM`, in reverse order.
2. The workload moves to `exited`, with the outcome.
3. The virtual machine stays up. People can still read its logs and copy files out.
4. A `delete` or the end of its lease releases it. With `run --rm`, that happens at once.

An `app` or `worker` workload gets to `exited` in the same way if its policy isn't `always`. In an `empty` or `agent` workload, the container has no main process that could end. It gets there only by a `stop`.

`active_deadline` counts from the first `start`. When it passes, afakt stops the containers, and the outcome is `failed`.

## Disconnects

A terminal closes, a laptop goes to sleep, or somebody kills `afakt`. What happens next depends on the command:

| Command | After a disconnect |
| --- | --- |
| `run` | The main process gets the same stop as from `stop`. The workload is then `exited` and keeps its files |
| `run --rm` | afakt also deletes the workload (proposed) |
| `run -d`, or `run` after the detach keys | The workload goes on (proposed) |
| `exec` | The command goes on. `attach --exec` connects to it again |
| `shell` | Like `exec` (proposed) |
| `attach`, `logs` | Only the viewer goes away |

The reason for the difference is what people expect. `run` stands for one command in the foreground, and closing the terminal means that nobody waits for it anymore. `exec` starts work in a workload that exists anyway.

- **The detach keys** are `ctrl-p ctrl-q`, and `--detach-keys` changes them.
- **The host notices the disconnect,** not the guest. With a server, that's the server, because it holds the client's stream. It sends the stop to the supervisor through the worker. With `--local`, the supervisor notices by itself.
- **After `run --rm --local`, the supervisor also deletes the folder,** as its last step (proposed). The `afakt` process that would do it has ended.
- **A lost connection between the host's own processes isn't a disconnect.** When a worker restarts, `run` goes on. When the server restarts, `afakt` has 30 seconds to connect again before that counts as a disconnect (proposed).

## Lease

A lease limits the life of a workload. When the first of these runs out, afakt releases it:

| Limit | Counts | Change it with |
| --- | --- | --- |
| `ttl`, the time to live | From creation, always | `update --ttl` |
| `idle_timeout` | From the last use | `update --idle-timeout` |

- **In use** means that a launch, a command from `exec` or `shell`, or a main process runs (proposed). A holding container doesn't count, and neither does a paused workload. An app that waits for requests is in use, which leaves the `ttl` to end it.
- **The supervisor enforces both limits.** It keeps them on disk, and they work while the worker is down. Before a workload has a supervisor, the server watches its `ttl` (proposed).
- **In the code, the lease has states of its own,** from `requested` to `terminated` (`internal/domain/workload/lease.go`). They describe the worker's claim on a virtual machine. While the lease is `running`, the workload can be `created`, `idle`, `busy`, `exited`, or `quarantined`. Users and launches only see the state of the workload.
- **The lease generation** is a counter in the workload's record. It goes up at the boot, when a new worker takes over the workload, and at the release. `start` and `stop` don't change it. For each write that a guest causes, the database compares that number. It refuses an older one. That stops a worker that has lost its workload without noticing it.

## Release

Use `delete` to release a workload. If it's running, `-f` stops it first. In order:

1. The server sets the state to `releasing`. From here on, launches and commands can't get in.
2. The worker passes the request to the supervisor, which sets a timer. Then it sends the guest a request to shut down.
3. All processes in the guest end. The guest writes its data to the disks and unmounts them. After that it answers. **The answer means that the files are safe.**
4. When the answer or the timer comes, the supervisor destroys the virtual machine.
5. The worker deletes the scratch disk, and the disks of a workspace that nobody wants to keep.
6. The server records the workload as `released`, and that workspace too.

| Limit | Value |
| --- | --- |
| Grace period for the containers | `termination_grace` |
| Between `TERM` and `KILL` for the guest's own processes | 1 second (proposed) |
| The supervisor's timer | The grace period and 10 seconds (proposed) |

**A `delete` keeps the workspace, unless the caller adds `--discard`** (proposed). `run --rm` discards only a workspace that it created itself. With `--local`, all files go.

**A release that keeps the workspace is a park** (proposed). It follows the steps in the next section instead, because only a running guest can write the new disk generation. Except for `quarantined`, it works from any state, even while commands run. afakt destroys the virtual machine even when the guest hasn't saved its disks in time, and then the workspace is `lost`.

**When a limit runs out, the supervisor starts the release itself** and tells the server. It keeps the workspace.

- Without a worker, the supervisor still ends the virtual machine. The next worker continues with the disks.
- With `--local`, the folder stays until a `delete`.

**The record stays.** It's how afakt answers what ran, with which image, and how it ended. `view` shows a released workload, and `list -a` includes it. `prune` releases all `exited` workloads of the caller.

## Park and resume

Between two launches, a workload uses memory only to keep files. Parking saves the files and releases the workload. Resuming creates a new workload on the same workspace, which can happen days later and on another host.

**A workload parks 5 minutes after its last use,** the park delay, if these are true:

- it's `idle`,
- it isn't in use, as [Lease](#lease) defines that, so no command from `exec` or `shell` runs (proposed),
- its main container holds, so it has no main process,
- it isn't paused.

The supervisor measures the delay, because it knows which commands run. When the time is up, it tells the server, which starts the park (proposed). A command holds off the park for as long as it runs, even after a disconnect. Then only the `ttl` ends the workload.

The lease covers the rest. An `exited` workload never parks by itself, because `start` promises the same virtual machine.

### Park

| Step | Workspace | Workload |
| --- | --- | --- |
| 1. The server stops new launches and commands, in one transaction | `attached` to `parking` | `idle` to `releasing` |
| 2. The worker sends the park to the supervisor. If a command runs after all, the supervisor refuses, unless this is a release (proposed) | | |
| 3. The guest collects the diff and `/output`. The supervisor writes them to the host, and the worker stores them unread. People can look at them later without a machine | | |
| 4. The guest stops the containers. It writes the new disk generation and then unmounts the disks | | |
| 5. The supervisor detaches the disks and destroys the virtual machine | | |
| 6. The worker compresses, encrypts, and stores the disks | | |
| 7. The server records the new generation | `parking` to `parked` | `releasing` to `released` |

- **Until step 5, a park can fail.** That happens when the supervisor refuses, or an unmount fails or takes more than 30 seconds. The guest mounts the disks again, and the proxy starts the containers again (proposed). Both records go back to where they were.
- **From step 5 on, it can't go back.** The disks are on the host. If the worker crashes, the next one repeats steps 6 and 7 (proposed).

[Virtual machine disks](vm-disks.md) describes the stored format and the encryption.

**The disk generation** is a second counter, on the workspace. Each park raises it by one. The number is also in a file on the disk. On resuming, afakt compares the two, and refuses an old copy of a disk. It has nothing to do with the lease generation. afakt keeps the stored disks of the last park until the next one replaces them.

### Resume

1. In one transaction, the server moves the workspace from `parked` to `resuming` and creates a workload with a new ID.
2. A worker gets the disks and checks them against the record before it decrypts them. The server prefers the worker that still has a copy. Otherwise, another one with the same CPU architecture fetches them from the server's registry.
3. It claims a virtual machine, and the supervisor attaches a copy of the disks. The image digest is the one from before the park, never a newer one, because the saved files only make sense on top of it.
4. Before it mounts anything, the guest checks the generation. Then it mounts the disks. It doesn't run the bootstrap again.
5. Once the add-ons are ready, the proxy has the guest agent create the containers from the stored spec (proposed).
6. As after a `start`, the proxy runs the workload loop (proposed). Init containers run again, because the virtual machine is new.
7. Now the server records the workspace as `attached`, and the workload as `busy` with the launch, which starts. Without a launch, the workload is `idle` (proposed).

The database allows one live workload for each workspace. If two people resume the same one, the second gets `workload-busy`.

| Failure | Result |
| --- | --- |
| Something fails before step 7 | afakt releases the new workload. The workspace is `parked` again, at the same generation. The stored disks haven't changed, because the guest had a copy (proposed) |
| None of the workers and no registry has the disks | The workspace is `lost` |
| No worker has the right architecture | The error is `platform-mismatch`, and the workspace is still `parked` |

## Files

| Path | Disk | `stop` and `start` | Park and resume | `delete` |
| --- | --- | --- | --- | --- |
| `/workspace`, `/output` | Workspace | Kept | Kept | Kept without `--discard` |
| The home folder | Home | Kept | Kept | Kept without `--discard` |
| Scratch volumes | Scratch | Kept | Start again from the image | Gone |
| `/tmp`, `/var/tmp` | Scratch | Kept | Empty | Gone |
| Changes to a container's root, such as an installed package | Scratch | Kept | Gone | Gone |
| Docker's images and containers | Scratch | Kept | Gone | Gone |
| `/run`, `/dev/shm`, and processes | Memory | Gone | Gone | Gone |
| Logs of main processes | On the host | Kept | Kept for a while | Kept for a while |

With `--local`, there's no workspace resource, and `delete` removes all files.

## Lost

A workload is `lost` when afakt can't tell anymore what's in the virtual machine, or the machine is gone. [Supervision](supervision.md) has the details.

| Cause | How afakt notices |
| --- | --- |
| The supervisor ended | Its lock on the workload's folder is free |
| The guest stopped answering | It hasn't come back for 30 seconds |
| The guest rebooted (proposed) | It returns with another boot ID |
| The proxy or the hypervisor process ended | The supervisor sees it |
| The host failed | Its worker finds the free lock after a restart. If the host doesn't come back, an operator removes it from the server (proposed) |
| A quarantine ended with a destroy | The supervisor did it |

- **`lost` is final.** afakt doesn't start the workload again by itself, because it can't tell which work already happened.
- **An `attached` workspace becomes `lost` too** (proposed). An older parked copy would be behind the agent's conversation, so afakt never falls back to it by itself. An operator can restore the copy as a new workspace (proposed).
- **If a removed host comes back,** the server refuses its worker. The worker then destroys the virtual machines that still run there, and keeps their disks (proposed).
- **The disks and logs stay until somebody deletes the workload,** when the host still has them. Neither a worker nor a later command removes them on its own.

## In the first iteration

[Local workloads](../../../../explanation/workloads/index.md) have a shorter life:

- **`create` also starts the containers.** `start`, `stop`, and the states between them come later.
- **`delete` kills the virtual machine** without a shutdown, and deletes its folder. A record doesn't stay.
- **The lease has no limits.** A workload runs until a `delete` or a restart of the computer.
- **Pausing, parking, and launches** come later.
- **The transition table in `internal/domain/workload/state.go`** has these states. The way back from `releasing` to `idle` is missing, because nothing parks yet, and so is `quarantined`.

## Open questions

- **Which command deletes a workspace?** Recommendation: `afakt workspace release`, which refuses while a launch runs. For a workload that still exists, `delete --discard` does both.
- **How long does afakt keep parked disks?** Recommendation: until somebody releases the workspace. A limit can come later, once there are numbers on their size.
- **When does a workload count as in use?** Recommendation: as [Lease](#lease) proposes, because neither the idle timeout nor a park then ends a program that somebody started on purpose.
- **Is quarantine a state or a condition?** Recommendation: a state, as proposed under [States](#states). A launch claims its workload by the state, so it can't get into a workload in quarantine.
