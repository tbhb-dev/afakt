---
type: Architecture
title: Workload lifecycle
description: The states of a workload, the commands and events that move it between them, how its lease ends it, how suspending keeps its files, and what each step keeps or drops.
x-afakt-id: 01mag7azrse4ra5pqpesrtrr8e
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T04:02:20Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T04:02:20Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload lifecycle

A workload exists for as long as its virtual machine. This page follows it from `create` to its termination, and lists the states on the way, what moves it from one to the next, and which files are left afterwards. [Workload model](model.md) defines the terms.

Most of the design follows from these rules:

- **A virtual machine never comes back.** Once it stops, its workload has ended, and a later one gets a new ID. That way, an ID always refers to the same machine with the same files.
- **Files can stay without a machine.** The workspace is a resource of its own. Suspending saves it and frees the memory, and a new workload continues with it.

## States

![A workload starts in provisioning. create moves it to created, and a launch moves it straight to busy. Resuming without a launch moves it to idle. start moves it from created or exited to idle. A launch moves it from idle to busy and back. It gets to exited from idle or busy, by a stop or because its main processes ended. From provisioning, created, idle, busy, and exited, a termination moves it to terminating, and then to terminated. A suspend does the same from idle. If the suspend fails, the workload goes from terminating back to idle.](./lifecycle.d2)

| State | Meaning | What runs |
| --- | --- | --- |
| `provisioning` | A worker has the workload, and prepares its virtual machine and its workspace | The virtual machine, after a while |
| `created` | All containers exist. Their main processes haven't started | The virtual machine and the add-ons |
| `idle` | Started, and free for a launch of its agent | The containers |
| `busy` | Started, and a launch has claimed it | The containers and the launch |
| `exited` | The main processes have ended and don't start again | The virtual machine and the add-ons |
| `terminating` | A termination or a suspend is under way | Less and less |
| `terminated` | Ended as planned. Final | Nothing |
| `quarantined` | Cut off, because an attacker may control it (proposed). See [Containment](containment.md) | Nothing. afakt has paused the virtual machine |
| `lost` | Ended without a plan. Final | Nothing |

- **`idle` doesn't mean that nothing happens.** An app that serves requests is `idle` too, because the state only says whether a launch can claim the workload. The command line shows `idle` and `busy` as `running`.
- **A launch can only claim a workload that belongs to its agent.** A virtual machine serves one agent, or the workload without any agent, from its boot to its end. For a machine from the [warm pool](#warm-pool), that's fixed when the workload claims it (proposed). Another agent needs a new workload, and so does the first agent after a time without one. The new workload can take over the workspace. So `create` has to name the agent if a launch comes later (proposed). See [Workload identity](identity.md#from-the-workload-to-the-server).
- **Any state except `terminated` can turn into `lost`,** and all but these two into `quarantined`. The diagram leaves both states out.
- **`quarantined` ends in one of two ways.** When afakt destroys the virtual machine, the workload is `lost`, with the reason `quarantined`. When an operator accepts the risk and lifts the quarantine, it returns to its earlier state. Without its launch, a `busy` one becomes `idle`.
- **A failed suspend goes from `terminating` back to `idle`.** The files are still in the virtual machine, and the worker tries again later.

`exited` also has an outcome:

| Outcome | Cause |
| --- | --- |
| `succeeded` | All main containers ended with exit code 0 |
| `failed` | One of them ended with another code, a plain init container failed, or the active deadline passed. For the deadline, the reason is `deadline-exceeded` |
| `stopped` | Somebody used `stop` |

### Three uses of terminated

The word is common for the end of something, so three things have a state with this name. These pages always say which one they mean:

| Whose state | Meaning of `terminated` | What still exists |
| --- | --- | --- |
| The workload's | It ended as planned. Final | Its record, and the workspace unless somebody discarded it |
| A container's, in the [status](model.md#status) | Its main process has ended. Not final, because a restart makes it `running` again | The container with its files, and the virtual machine |
| The lease's, in today's code | The worker has given up the virtual machine: after a planned end, a failed boot, a crash, or an expired or revoked lease | The record of the workload, which is then `terminated` or `lost` |

An `exited` workload shows the difference best. All its main containers are `terminated`, and the workload isn't.

### Changing the state

The state is a column of the workload's record. Each change is an update that also checks the old state, and of two processes that try at once, only one succeeds. A launch, for one, claims its workload with this statement:

```sql
UPDATE workloads SET state = 'busy', updated_at = now()
WHERE id = ? AND state = 'idle' AND agent_id = ?
```

The condition on the agent is proposed. If the update doesn't match a row, the launch can't have the workload:

- **If the workload isn't free,** the error is `workload-busy`.
- **If it belongs to another agent, or to none,** waiting doesn't help. The error says that the launch needs a new workload (proposed).

A transaction that touches a workload and its launches updates the workload first. With the same order everywhere, two of them can't block each other. For each workload, the database allows one live launch.

## Commands

The commands take their names from Docker. Most act on the whole workload, and `-c NAME` picks one container:

| Command | Without `-c` | With `-c NAME` |
| --- | --- | --- |
| `start`, `stop`, `restart`, `kill`, `pause`, `unpause` | The whole workload | One main container or sidecar. A plain init container isn't possible |
| `wait` | The default container, or all main containers with `--all` | That container |
| `update` | The lease and the restart policy | Limits for CPU and memory |
| `create`, `run`, `delete`, `prune`, `view`, `list`, `port`, `preview`, `editor` | The workload, or all of them | Not possible |

[Command execution](command-execution.md#choice-of-the-container) has the others, for programs, output, and files, and [Network ingress](network-ingress.md) has `port` and `preview`.

### Path of a command

With a server, a command takes one of these paths:

| Commands | Path from the server | Reason |
| --- | --- | --- |
| `create`, `start`, `stop`, `restart`, `delete`, `update`, `prune` | A [Temporal](https://docs.temporal.io/) workflow for the workload, the worker, the control socket | They change the spec or end something. A crash of the server halfway must not lose them, and each leaves a record of the change |
| `exec`, `shell`, `attach`, `logs`, `stats`, `top`, `fs`, `diff`, `wait`, `port`, `debug` | The supervisor connection | They only read, or send data back and forth |
| `kill`, `pause`, `unpause` | The supervisor connection, after the audit record (proposed) | They work at once and don't change the spec |
| Destroying or pausing the virtual machine | The worker, the control socket | The proxy reads what arrives on the supervisor connection, and a guest could control the proxy |
| `view`, `list` | The server's own records | They work without the workload |

`run` is a `create`, a `start`, and an `attach` or a launch (proposed). [Network ingress](network-ingress.md) has the paths of `preview` and `editor`.

With `--local`, `afakt` uses the control socket for everything. The flags and the output are the same. `preview` and `editor` need a server.

In the API, most of these are `POST /workloads/{id}/VERB`, with the verb of the command: `start`, `stop`, `restart`, `kill`, `pause`, `unpause`, and `wait`. For `delete`, the verb is `terminate` (proposed), because the record stays. A container has the path `/workloads/{id}/containers/{name}`, with `/top`, `/stats`, `/changes`, and `/files` below it. [Command execution](command-execution.md#routes-and-permissions) has the routes for `attach` and `logs`.

## Create

`create` prepares everything and starts nothing.

**What to run** comes from one of these:

| Input | Result |
| --- | --- |
| `-f FILE` | The spec in the file, as YAML or JSON |
| `--template NAME`, or `NAME@VERSION` | The spec from a [template](model.md#templates). Other flags override its fields |
| `--image REF`, and a command after `--` | A workload with one container |

Without `--type`, a workload with a command is a `job`, and one without is `empty`. Other flags set single fields: `--name`, `--repo` with `--ref`, `--ttl`, `--idle-timeout`, `--restart`, `--cpus`, `--memory`, and `--security`. `--addon NAME` can occur more than once.

`--agent ID` names the agent that the workload belongs to (proposed). It's in the workload's record and not in the spec, because many agents can use the same template. When afakt creates a workload for a launch, it sets the agent itself.

| Step | What happens | Who does it |
| --- | --- | --- |
| 1 | Fill in the spec, check it against policy, and resolve image tags to digests | Server |
| 2 | Pick a worker. The workload is now `provisioning`, and its `ttl` starts to count | Server |
| 3 | Claim a virtual machine from the [warm pool](#warm-pool), or boot one. See [Supervision](supervision.md#start) | Worker |
| 4 | Prepare the disks and attach them | Worker, then supervisor |
| 5 | Fill the workspace, and a new home disk from the image. See [Filling the workspace](#filling-the-workspace) | Guest agent |
| 6 | Wait for the add-ons to pass their checks | Proxy |
| 7 | Create the containers | Guest agent, when the proxy asks |

With `--local`, `afakt` takes the steps of the server and the worker.

The supervisor reports the end of step 7, and the server records the workload as `created`. It uses memory, although nothing of the spec runs yet. `create` prints the ID after step 2, and `--wait` makes it wait until step 7.

### Warm pool

Booting takes time, so a worker keeps virtual machines that are ready before anybody asks (proposed):

- **They're alike in groups.** A group has one set of container images, one CPU architecture, one hypervisor, and one size (proposed). A workload with any other container image boots a machine of its own. For each group, the worker keeps at least one free machine, unless its configuration says otherwise. On macOS there's no pool (proposed), because each disk that arrives after the boot takes over a second.
- **A claim takes one out of the pool,** and the worker boots a replacement at once. Until then, nothing of any workload has run in the machine, so the claim can still decide which agent it serves. No machine goes back to the pool, because processes, memory, and secrets of the workload could still be in it.
- **After 1 hour, a free machine is too old,** and the worker replaces it. That way, new images get into the pool.
- **They count against what the worker can run,** as machines with a workload do.
- **If no machine fits,** the worker boots one. That only takes longer.

### Filling the workspace

The guest mounts the workspace and home disks. It fetches the commit, checks it out, and answers. After the answer it runs the repository's own setup script and sends a report at the end.

| Limit | Value |
| --- | --- |
| Until the answer | 10 minutes, or up to 1 hour if the caller asks |
| Until the report | The limit of the setup script, and 5 minutes |

- **When this step fails or runs out of time, afakt destroys the virtual machine.** Nobody knows what's on its disks, so afakt never uses them again. Another try gets a new machine and empty disks.
- **A failed setup script alone doesn't count as a failure.** The report says so, and the workload goes on. A person or an agent can often repair the setup.

## Start

`start` works from `created` and from `exited`. It goes to the supervisor, and the proxy runs the reconcile loop, with the order from [Workload model](model.md#containers). For each container, the proxy has the guest agent start it. Once the main containers run, the supervisor reports it and the state becomes `idle`.

- **Init containers run once for each virtual machine.** A second `start` skips the plain ones and starts the sidecars again.
- **Containers keep their files.** `start` after `stop` runs the main process again in the same container.
- **`start -c NAME`** starts one stopped container, if the init containers have run.
- **`start -a`** connects to the output of the default container, and `-i` also to its input.

`run` is `create`, `start`, and `attach` in one command. It returns the exit code of the default container. The codes 125 to 127 stand for failures of afakt itself.

| Flag of `run` | Effect |
| --- | --- |
| `-d` | Prints the ID and returns once the workload has started |
| `-i`, `-t` | Connects the input, or gives the program a terminal. A spec from a file has to set `stdin` or `tty` for that |
| `--rm` | Deletes the workload when the default container ends. A `job` with more than one main container completes first |

`afakt workload run --image REF -- make test` is the shortest way to run a command: a new workload, its output, and its exit code.

## Stop and pause

| Command | Effect | State afterwards |
| --- | --- | --- |
| `stop` | `TERM` to the main containers, then to the sidecars in reverse order. `KILL` for what's left after the grace period | `exited`, with outcome `stopped` |
| `stop -c NAME` | The same for one container | Unchanged while another main container runs |
| `restart` | `stop`, then `start` | `idle` |
| `kill` | A signal to all main processes and sidecars, `KILL` by default. `-s` picks another. The restart policy applies afterwards | Depends on the policy |
| `pause`, `unpause` | Freeze all processes in the containers, or let them go on | Unchanged. The condition `Paused` is true |

- **`stop` keeps the virtual machine.** The ID is still valid, and `start`, `logs`, `diff`, and `fs` work. Freeing the memory takes a `delete`. Services of [add-ons](add-ons.md) such as Docker go on too.
- **`stop` refuses while a launch runs,** unless the caller adds `--allow-busy`. The launch then ends as cancelled.
- **The grace period** is `termination_grace` from the spec, 10 seconds by default, or `-t`. Neither can be more than 60 seconds (proposed).
- **`restart` works in the same virtual machine,** and init containers don't run again. With `-c NAME`, it restarts one container. Each one raises `restart_count`.
- **`kill -s` takes** `INT`, `TERM`, `KILL`, `HUP`, and `WINCH`. With `--exec ID`, the signal goes to a command and not to a container.
- **`KILL` ends the whole container** through [`cgroup.kill`](https://docs.kernel.org/admin-guide/cgroup-v2.html), commands from `exec` included. A process can't escape it with a fork.
- **`pause` uses the [freezer](https://docs.kernel.org/admin-guide/cgroup-v2.html) of cgroups,** as Docker does. It also freezes commands and launches in the container, and a new `exec` there fails with `container-paused`.
- **A paused workload still costs memory.** The virtual machine, the guest agent, the guest connection, and the clocks of the lease go on. The `idle_timeout` counts too.

Three actions sound alike, and differ in what's left:

| Action | What stands still | Who does it |
| --- | --- | --- |
| `pause` | The processes in the containers. The virtual machine runs | A person |
| Pausing the virtual machine | Everything in it, the guest agent included | Only [quarantine](containment.md) |
| Suspending the workspace | Nothing. The virtual machine is gone, and the files are saved | afakt. See [Suspend](#suspend) |

`pause` can't stop the virtual machine instead. The guest agent would stand still as well, and both ends of the guest connection would treat the session as broken. See [Supervision](supervision.md#unresponsive-guest).

All these commands go through the guest, and a hostile guest can ignore them. `delete` works without the guest's help.

## Exit

When a main process ends, the restart policy either runs it again or doesn't. A job completes once that has happened to its last main container:

1. The sidecars get `TERM`, in reverse order.
2. The workload moves to `exited`, with the outcome.
3. The virtual machine stays up. People can still read its logs and copy files out.
4. A `delete` or the end of its lease terminates it. With `run --rm`, that happens at once.

An `app` or `temporal-worker` workload gets to `exited` in the same way if its policy isn't `always`. In an `empty` or `agent` workload, the container has no main process that could end. It gets there only by a `stop`.

**The exit code** of the whole workload is the one of the default container. `run` returns it, and `wait` prints it.

`active_deadline` counts from the first `start`. When it passes, afakt stops the containers, and the outcome is `failed`.

### Wait

`wait` blocks until something has happened:

| Option | Waits until |
| --- | --- |
| `--for exited`, the default | The default container has ended. `-c NAME` picks another, and `--all` waits for all main containers. It then prints the exit code, with one line for each container |
| `--for ready` | The condition `ContainersReady` is true (proposed) |
| `--for terminated` | The workload is `terminated` |
| `--timeout TIME` | The time is over, at the latest |

In an `empty` or `agent` workload, `--for exited` waits for a `stop` or the end of the lease.

## Disconnects

A terminal closes, a laptop goes to sleep, or somebody kills `afakt`. What happens next depends on the command:

| Command | After a disconnect |
| --- | --- |
| `run` | The main process gets the same stop as from `stop`. The workload is then `exited` and keeps its files |
| `run --rm` | afakt also deletes the workload (proposed) |
| `run -d`, or `run` after the detach keys | The workload goes on (proposed) |
| `exec` | The command goes on. `attach --exec` connects to it again |
| `shell` | Like `exec` |
| `attach`, `logs` | Only the viewer goes away |

The reason for the difference is what people expect. `run` stands for one command in the foreground, and closing the terminal means that nobody waits for it anymore. `exec` starts work in a workload that exists anyway.

- **The detach keys** are `ctrl-p ctrl-q`, and `--detach-keys` changes them.
- **The host notices the disconnect,** not the guest. With a server, that's the server, because it holds the client's stream. It sends the stop to the supervisor through the worker. With `--local`, the supervisor notices by itself.
- **After `run --rm --local`, the supervisor also deletes the folder,** as its last step (proposed). The `afakt` process that would do it has ended.
- **A lost connection between the host's own processes isn't a disconnect.** When a worker restarts, `run` goes on. When the server restarts, `afakt` has 30 seconds to connect again before that counts as a disconnect (proposed).

## Lease

A lease limits the life of a workload. When the first of these runs out, afakt terminates it:

| Limit | Counts | Change it with |
| --- | --- | --- |
| `ttl`, the time to live | From creation, always | `update --ttl` |
| `idle_timeout` | From the last use | `update --idle-timeout` |

- **In use** means that a launch, a command from `exec` or `shell`, or a main process runs (proposed). A container with `hold` doesn't count, and neither does a paused workload. An app that waits for requests is in use, which leaves the `ttl` to end it.
- **The supervisor enforces both limits.** It keeps them on disk, and they work while the worker is down. Before a workload has a supervisor, the server watches its `ttl` (proposed).
- **In the code, the lease has states of its own,** from `requested` to `terminated` (`internal/domain/workload/lease.go`). They describe the worker's claim on a virtual machine. While the lease is `running`, the workload can be `created`, `idle`, `busy`, `exited`, or `quarantined`. A `terminated` lease can belong to a workload that's `lost`, as [Three uses of terminated](#three-uses-of-terminated) explains. Users and launches only see the state of the workload.
- **The lease generation** is a counter in the workload's record. It goes up at the boot, when a new worker takes over the workload, and at the termination. `start` and `stop` don't change it. For each write that a guest causes, the database compares that number. It refuses an older one. That stops a worker that has lost its workload without noticing it.

## Termination

Use `delete` to terminate a workload. It asks for a confirmation, which `--yes` skips. A running workload also needs `-f`, which stops it first. In order:

1. The server sets the state to `terminating`. From here on, launches and commands can't get in.
2. The worker passes the request to the supervisor, which sets a timer. Then it sends the guest a request to shut down.
3. All processes in the guest end. The guest writes its data to the disks and unmounts them. After that it answers. **The answer means that the files are safe.**
4. When the answer or the timer comes, the supervisor destroys the virtual machine.
5. The worker deletes the scratch disk, and the disks of a workspace that nobody wants to keep.
6. The server records the workload as `terminated`, and that workspace as `deleted` (proposed).

| Limit | Value |
| --- | --- |
| Grace period for the containers | `termination_grace` |
| Between `TERM` and `KILL` for the guest's own processes | 1 second (proposed) |
| The supervisor's timer | The grace period and 10 seconds (proposed) |

**A `delete` keeps the workspace, unless the caller adds `--discard`** (proposed). `run --rm` discards only a workspace that it created itself. With `--local`, all files go.

**A termination that keeps the workspace is a suspend** (proposed). It follows the steps in the next section instead, because only a running guest can write the new disk generation. Except for `quarantined`, it works from any state, even while commands run. afakt destroys the virtual machine even when the guest hasn't saved its disks in time, and then the workspace is `lost`.

**When a limit runs out, the supervisor starts the termination itself** and tells the server. It keeps the workspace.

- Without a worker, the supervisor still ends the virtual machine. The next worker continues with the disks.
- With `--local`, the folder stays until a `delete`.

**The record stays.** It's how afakt answers what ran, with which image, and how it ended. `view` shows a terminated workload, and `list -a` includes it.

**`prune` terminates many at once:** all `exited` workloads of the caller in the current project. It asks first, unless there's `--yes`. `--filter` narrows the choice, and can occur more than once:

| Filter | Workloads |
| --- | --- |
| `until=TIME` | Those that are older |
| `type=TYPE` | Those of one type |
| `label=KEY=VALUE` | Those with the label |
| `state=idle` | Also those that are `idle`, such as a forgotten one for `shell` |

## Suspend and resume

Between two launches, a workload uses memory only to keep files. Suspending the workspace saves the files and terminates the workload. Resuming creates a new workload on the same workspace, which can happen days later and on another host. As with a suspended Kubernetes [Job](https://kubernetes.io/docs/concepts/workloads/controllers/job/#suspending-a-job), what ran is gone, and nothing keeps its memory. Here, though, the files stay.

The workspace has states of its own:

| State of the workspace | Meaning |
| --- | --- |
| `preparing` | afakt gets its image and makes its disks |
| `attached` | A live workload has its disks |
| `suspending`, `resuming` | On the way |
| `suspended` | No workload has it. Its disks are stored |
| `deleted` (proposed) | Somebody deleted it. Final |
| `lost` | Its files are gone. Final, unless an operator restores an older copy |

**afakt suspends a workspace 5 minutes after the last use of its workload.** This time is the auto-suspend delay. The workload has to meet these conditions:

- it's `idle`,
- it isn't in use, as [Lease](#lease) defines that, so no command from `exec` or `shell` runs (proposed),
- its main container has `hold`, so there's no main process,
- it isn't paused.

The supervisor measures the delay, because it knows which commands run. When the time is up, it tells the server, which starts the suspend (proposed). A command delays the suspend for as long as it runs, even after a disconnect. Then only the `ttl` ends the workload.

The lease covers the rest. The workspace of an `exited` workload is never suspended by itself, because `start` promises the same virtual machine.

### Suspend

| Step | Workspace | Workload |
| --- | --- | --- |
| 1. The server stops new launches and commands, in one transaction | `attached` to `suspending` | `idle` to `terminating` |
| 2. The worker sends the request to the supervisor. If a command runs after all, the supervisor refuses, unless this is a termination (proposed) | | |
| 3. The guest collects the diff and `/output`. The supervisor writes them to the host, and the worker stores them unread. People can look at them later without a machine | | |
| 4. The guest stops the containers. It writes the new disk generation and then unmounts the disks | | |
| 5. The supervisor detaches the disks and destroys the virtual machine | | |
| 6. The worker compresses, encrypts, and stores the disks | | |
| 7. The server records the new generation | `suspending` to `suspended` | `terminating` to `terminated` |

- **Until step 5, a suspend can fail.** That happens when the supervisor refuses, or an unmount fails or takes more than 30 seconds. The guest mounts the disks again, and the proxy starts the containers again (proposed). Both records go back to where they were.
- **From step 5 on, it can't go back.** The disks are on the host. If the worker crashes, the next one repeats steps 6 and 7 (proposed).

[VM disks](vm-disks.md) describes the stored format and the encryption.

**The disk generation** is a second counter, on the workspace. Each suspend raises it by one. The number is also in a file on the disk. On resuming, afakt compares the two, and refuses an old copy of a disk. It has nothing to do with the lease generation. afakt keeps the stored disks of the last suspend until the next one replaces them.

### Resume

1. In one transaction, the server moves the workspace from `suspended` to `resuming` and creates a workload with a new ID.
2. A worker gets the disks and checks them against the record before it decrypts them. The server prefers the worker that still has a copy. Otherwise, another one with the same CPU architecture fetches them from the server's registry.
3. It claims a virtual machine from the warm pool, and the supervisor attaches a copy of the disks. The image digest is the one from before the suspend, never a newer one, because the saved files only make sense on top of it.
4. Before it mounts anything, the guest checks the generation. Then it mounts the disks. It doesn't run the setup script again.
5. Once the add-ons are ready, the proxy has the guest agent create the containers from the stored spec (proposed).
6. As after a `start`, the proxy runs the reconcile loop (proposed). Init containers run again, because the virtual machine is new.
7. Now the server records the workspace as `attached`, and the workload as `busy` with the launch, which starts. Without a launch, the workload is `idle` (proposed).

The database allows one live workload for each workspace. If two people resume the same one, the second gets `workload-busy`.

| Failure | Result |
| --- | --- |
| Something fails before step 7 | afakt terminates the new workload. The workspace is `suspended` again, at the same generation. The stored disks haven't changed, because the guest had a copy (proposed) |
| None of the workers and no registry has the disks | The workspace is `lost` |
| No worker has the right architecture | The error is `platform-mismatch`, and the workspace is still `suspended` |

## Files

| Path | Disk | `stop` and `start` | Suspend and resume | `delete` |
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

## View, list, and update

| Command | Shows or changes |
| --- | --- |
| `view` | The spec, the state and its outcome, the conditions, the lease, each container with its status and its effective [security level](security-presets.md), and the add-ons with their versions. `--execs` adds the running commands, and `--json` prints the record |
| `list` | One line for each running workload: ID, name, type, state, how many of its containers run, age, and what's left of the lease. `-a` adds those that aren't running, `-q` prints only IDs, and `--filter` takes the same filters as `prune` |
| `update` | `--ttl` and `--idle-timeout`, `--restart` for the restart policy, and `-c NAME` with `--cpus` and `--memory` for the limits of a container |

**`update` never changes** the size of the virtual machine, the security settings, the add-ons, or the list of containers. These are final at `create`.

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
- **An `attached` workspace becomes `lost` too** (proposed). An older stored copy would be behind the agent's conversation, so afakt never falls back to it by itself. An operator can restore the copy as a new workspace (proposed).
- **If a removed host comes back,** the server refuses its worker. The worker then destroys the virtual machines that still run there, and keeps their disks (proposed).
- **The disks and logs stay until somebody deletes the workload,** when the host still has them. Neither a worker nor a later command removes them on its own (proposed).

## Compared with Docker

The commands work as in Docker, except for this. `kubectl` is further away: it has no `start`, `stop`, `pause`, or `kill`, and `rollout restart` creates new pods.

| Command | What's different in afakt |
| --- | --- |
| `create` | It can take a spec with more than one container. The result uses memory, and its `ttl` counts |
| `run` | A lost connection stops the program. In Docker, it goes on |
| `start` | It also runs init containers, once for each virtual machine |
| `stop` | It has an order: main containers first, then sidecars |
| `kill` | `--exec` sends a signal to one command |
| `pause` | Nothing for a container. The virtual machine runs on |
| `wait` | Docker's command only waits for the end. `--for` can pick something else, such as `ready` |
| `delete`, `prune` | Docker has `rm`. In afakt, the record stays |
| `view`, `list` | Docker has `inspect` and `ps`. `list` has a line for each workload, and not for each container |
| `update` | It also changes the lease |

## Tests that have to pass

- `run --local --rm` boots a virtual machine, runs one command, and returns its exit code, without a server, a worker, or a database.
- `list`, `logs`, `exec`, `stop`, `start`, and `delete` work on a local workload with one container and on one with two.
- After `stop` and `start`, the ID, the files, and Docker's images are the same.
- With a paused container, the guest agent still answers after more than 30 seconds, and `exec` works in another container.
- Of two launches that claim the same workload at once, one gets `workload-busy`.
- A launch of another agent never gets the workload, even if it's `idle`. The same goes for the first agent after a time without one.
- A guest refuses a disk with an older disk generation, and the server refuses a write with an older lease generation.

## In the first iteration

[Local workloads](../../../../explanation/workloads/index.md) have a shorter life:

- **The commands are** `create`, `exec`, `shell`, `list`, and `delete`. `run` and `view` are next. `start`, `stop`, and `logs` wait for the new guest connection.
- **`create` also starts the container.** A command after `--` becomes its main process, and when that ends, the workload is `exited`.
- **`delete` kills the virtual machine** without a shutdown, and deletes its folder. A record doesn't stay.
- **The lease has no limits.** A workload runs until a `delete` or a restart of the computer.
- **Pausing, suspending, and launches** come later.
- **The code still uses the old words.** The states `terminating` and `terminated` are `releasing` and `released` there. `terminated` also exists in the code, but only as a state of the lease, in `internal/domain/workload/lease.go`.
- **The transition table in `internal/domain/workload/state.go`** has the states of this page under those names. The way back from `releasing` to `idle` is missing, because nothing suspends yet, and so is `quarantined`.

## Open questions

- **Which command deletes a workspace?** Recommendation: `afakt workspace delete`, which refuses while a launch runs. For a workload that still exists, `delete --discard` does both.
- **How long does afakt keep the disks of a suspended workspace?** Recommendation: until somebody deletes the workspace. A limit can come later, once there are numbers on their size.
- **When does a workload count as in use?** Recommendation: as [Lease](#lease) proposes, because neither the idle timeout nor a suspend then ends a program that somebody started on purpose.
- **Is quarantine a state or a condition?** Recommendation: a state, as proposed under [States](#states). A launch claims its workload by the state, so it can't get into a workload in quarantine.
- **How does a workload get its agent?** A launch can only use a workload of its own agent, so the agent has to be known at the creation. Recommendation: `--agent` on `create`, as proposed under [Create](#create). Without it, the workload never takes a launch.
- **Do `kill` and `pause` need a Temporal workflow?** Recommendation: no, for containers. They should work at once, and the audit record comes first. Ending or pausing the virtual machine always goes through the worker.
- **Which labels can a filter find?** `prune` and `list` filter by label, but the spec has no field for labels yet. Recommendation: add `labels` to the spec together with the filter.
- **What does the server call the end of a workload in its API?** Recommendation: `terminate`, like the states. The command stays `delete`, as people know it from Docker and Kubernetes.
