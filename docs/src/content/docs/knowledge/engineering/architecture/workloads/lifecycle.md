---
type: Architecture
title: Workload lifecycle
description: The states of a workload, the commands and events that move it between them, how its lease ends it, and where its workspace takes over.
x-afakt-id: 01mag7azrse4ra5pqpesrtrr8e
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
sidebar: {order: 2}
x-afakt-paths:
  - internal/domain/workload/
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-keeps-workspace.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-removes-files.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-stuck.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/remove-ended.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/run-command/run-new-workload.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/same-as-server.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/start-command/start-keeps-files.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/stop-workload.yaml
    - ../../../../../../requirements/ended-workload-files.yaml
    - ../../../../../../requirements/run-rm.yaml
    - ../../../../../../requirements/server/interrupted-create.yaml
    - ../../../../../../requirements/server/one-resume.yaml
    - ../../../../../../requirements/supervisor/computer-sleep.yaml
    - ../../../../../../requirements/supervisor/own-machine.yaml
    - ../../../../../../requirements/supervisor/run-disconnect.yaml
    - ../../../../../../requirements/supervisor/time-limit.yaml
    - ../../../../../../requirements/worker/disks-until-saved.yaml
    - ../../../../../../requirements/worker/incomplete-changes.yaml
    - ../../../../../../requirements/worker/resume-with-files.yaml
    - ../../../../../../requirements/worker/second-start.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload lifecycle

A workload runs its containers in a virtual machine, and it ends when they do. This page follows it from `create` to its termination, and lists the states on the way, what moves it from one to the next, and which files are left afterwards. [Workload model](model.md) defines the terms.

Most of the design follows from these rules:

- **The command sets how long it runs.** When a workload's command has ended, its container and its virtual machine stop, and the files stay. No memory is in use then.
- **A virtual machine boots once.** `start` gives an ended workload a new one, with the same disks and the same ID (proposed). That way, an ID always refers to the same files.
- **Files can stay without a workload.** The workspace is a resource of its own. Suspending saves it, and a new workload continues with it, also on another host. [Workspace architecture](../workspaces/index.md) describes it.

## States

![A workload begins in waiting. When a worker claims it, it moves to provisioning, then to created once its containers exist, and to running once they have started. After a stop, or because its main processes ended, it moves to exited. A start moves it from there back to waiting. From waiting, provisioning, created, running, and exited, a termination moves it to terminating, and then to terminated. A suspend does the same from exited.](./lifecycle.d2)

| State | Meaning | What runs |
| --- | --- | --- |
| `waiting` | No worker has claimed the workload yet. See [Workload scheduling](scheduling.md#the-states-of-a-start) | Nothing |
| `provisioning` | A worker has claimed the workload, and prepares its virtual machine and its disks | The virtual machine, after a while |
| `created` | All containers exist, and no main process has started | The virtual machine and the add-ons |
| `running` | The main containers have started | The containers |
| `exited` | The main processes have ended and don't start again | Nothing. The disks are on the host |
| `terminating` | A termination or a suspend is under way | Less and less |
| `terminated` | Ended as planned. Final | Nothing |
| `quarantined` | Cut off, because an attacker may control it (proposed). See [Containment](containment.md) | Nothing. afakt has paused the virtual machine |
| `lost` | Ended without a plan. Final | Nothing |

- **A workload with `--local` never waits.** It begins in `provisioning`, because the computer is already certain.
- **`running` doesn't say what for.** Only whoever started the workload knows whether an agent, a test, or an app runs in it.
- **The workload's record has no agent.** The agents layer keeps in its own records of launches which agent may use a workload. [One principal for each boot](../agents/identity.md#one-principal-for-each-boot) has the rule. Another agent gets a new workload, which can take over the workspace.
- **Any state except `terminated` can turn into `lost`,** and each one with a virtual machine into `quarantined`. The diagram leaves both states out.
- **A `quarantined` workload keeps its room on the worker,** as long as its virtual machine exists.
- **`quarantined` ends in one of two ways.** When afakt destroys the virtual machine, the workload is `lost`, with the reason `quarantined`. When an operator accepts the risk and lifts the quarantine, it returns to its earlier state. If an agent launch ran in it, the agents layer has already ended that launch and now stops the workload.
- **A failed `start` leads back to `exited`** (proposed), with the reason. If a workload fails before ever reaching `created`, afakt terminates it. A `stop` while it's `waiting` has the same two results.
- **After a failed start, the disks stay if they have files from an earlier boot** (proposed). afakt changes nothing on them, and the next `start` checks them again. New disks have nothing to lose, so afakt never uses them again. After a failed [resume](../workspaces/suspend-and-resume.md#resume), only the copy goes, and the stored disks stay.

`exited` also has an outcome:

| Outcome | Cause |
| --- | --- |
| `succeeded` | All main containers ended with exit code 0 |
| `failed` | One of them ended with another code, a plain init container failed, or the active deadline passed. For the deadline, the reason is `deadline-exceeded` |
| `stopped` | Somebody used `stop`, or nobody used the workload anymore. See the [auto-suspend delay](../workspaces/suspend-and-resume.md#auto-suspend-delay) |

### Uses of the `terminated` state

The word is common for the end of something, so two items have a state with this name. These pages always say which one they mean:

| Whose state | Meaning of `terminated` | What still exists |
| --- | --- | --- |
| The workload's | It ended as planned. Final | Its record, and the workspace unless somebody discarded it |
| A container's, in the [status](model.md#status) | Its main process has ended. Not final, because a restart or a `start` makes it `running` again | The container's files |

An `exited` workload shows the difference best. All its main containers are `terminated`, and the workload isn't, because it can start again.

### Changing the state

The state is a column of the workload's record. Each change is an update that also checks the old state, and of two processes that try at once, only one succeeds.

**Each start also has a row of its own,** which says whether it waits, runs, or has ended. A workload has at most one that hasn't ended. If two callers `start` an `exited` workload at once, the second gets `workload-busy`. [The states of a start](scheduling.md#the-states-of-a-start) has the details.

The row also has the request key of the start, so that a repeated request can find it. Keys belong to a project and to one of two namespaces: `api` for those that a caller sends, and `internal` for those that the server makes up. One key in both gives two starts, and neither namespace can reach the other's. No route creates a start yet.

A transaction that touches a workload and its start updates the workload first. With the same order everywhere, two of them can't block each other.

## Commands

The commands take their names from Docker. Most act on the workload as a whole, and `-c NAME` picks one container:

| Command | Without `-c` | With `-c NAME` |
| --- | --- | --- |
| `start`, `stop`, `restart`, `kill`, `pause`, `unpause` | The whole workload | One main container or sidecar. A plain init container isn't possible |
| `wait` | The default container, or all main containers with `--all` | That container |
| `update` | The lease and the restart policy | Limits for CPU and memory |
| `create`, `run`, `delete`, `prune`, `view`, `list`, `port`, `preview`, `editor` | The workload, or all workloads | Not possible |

[Command execution](command-execution.md#choice-of-the-container) has the others, for programs, output, and files, and [Network ingress](network-ingress.md) has `port` and `preview`.

### Path of a command

With a server, a command takes one of these paths:

| Commands | Path from the server | Reason |
| --- | --- | --- |
| `create`, `start` | The [workload dispatcher](../../../terms/workload-dispatcher.md), the scheduler, and the [workload runner](../../../terms/workload-runner.md) on the worker | The server first has to choose a worker. See [Workload scheduling](scheduling.md) |
| `stop`, `restart`, `delete`, `update`, `prune` | A [Temporal](https://docs.temporal.io/) workflow for the workload, the worker, the control socket. While the workload waits, a change of its row is enough | They change the spec or end something. A crash of the server halfway must not lose them. If the database is down, the server sends `stop` and `delete` straight to the worker instead, because [neither waits for its record](../audit/writing.md#effect-first) (proposed) |
| `exec`, `shell`, `attach`, `logs`, `stats`, `top`, `fs`, `diff`, `wait`, `port`, `debug` | The supervisor connection | They only read, or send data back and forth |
| `kill`, `pause`, `unpause` | The supervisor connection. `unpause` waits for its [audit record](../audit/writing.md#one-rule-for-each-branch), and the other two don't (proposed) | They work at once and don't change the spec |
| Destroying or pausing the virtual machine | The worker, the control socket | The proxy reads what arrives on the supervisor connection, and a guest could control the proxy |
| `view`, `list`, and for an `exited` workload `wait`, `logs`, and `diff` | The server's own records, and what the host has stored | They work without the virtual machine. [Container processes](container-init.md#operations-on-an-ended-workload) lists what else does |

`run` is a `create` with an `attach` (proposed). [Network ingress](network-ingress.md) has the paths of `preview` and `editor`.

With `--local`, `afakt` uses the control socket for everything. The flags and the output are the same. `preview` and `editor` need a server.

In the API, most of these are `POST /workloads/{id}/VERB`, with the verb of the command: `start`, `stop`, `restart`, `kill`, `pause`, `unpause`, and `wait`. For `delete`, the verb is `terminate` (proposed), because the record stays. A container has the path `/workloads/{id}/containers/{name}`, with `/top`, `/stats`, `/changes`, and `/files` below it. [Command execution](command-execution.md#routes-and-permissions) has the routes for `attach` and `logs`.

## Create

`create` prepares everything, and then [starts](#start) the workload (proposed).

**What to run** comes from one of these:

| Input | Result |
| --- | --- |
| `-f FILE` | The spec in the file (YAML or JSON) |
| `--template NAME`, or `NAME@VERSION` | The spec from a [template](spec/templates.md). Other flags override its fields |
| `--image REF`, and a command after `--` | A workload with one container |

Without `--type`, a workload with a command is a `job`, and one without is `empty`. Other flags set single fields: `--name`, `--repo` with `--ref`, `--ttl`, `--idle-timeout`, `--restart`, `--cpus`, `--memory`, `--worker-selector`, `--priority`, and `--security`. `--addon NAME` can occur more than once.

| Step | What happens | Who does it |
| --- | --- | --- |
| 1 | Fill in the spec, check it against policy, resolve image tags to digests, and refuse it if [no worker could ever run it](scheduling.md#a-spec-that-fits-nowhere) | Server |
| 2 | Store the workload as `waiting`, with its ID | Server |
| 3 | Choose a worker. That one downloads missing images and claims the workload, which is now `provisioning`. Its `ttl` starts to count. See [Workload scheduling](scheduling.md) | Server, then worker |
| 4 | Take a virtual machine from the [warm pool](#warm-pool), or boot one. See [Supervision](supervision.md#start) | Worker |
| 5 | Prepare the disks and attach them | Worker, then supervisor |
| 6 | Hydrate the workspace, and copy the image's home folder to a new home disk. See [Hydration](../workspaces/contents.md#hydration) | Guest agent |
| 7 | Wait for the add-ons to pass their checks | Proxy |
| 8 | Create the containers | Guest agent, when the proxy asks |

With `--local`, `afakt` takes the steps of the server and the worker, except for the choice of a worker.

The supervisor reports the end of step 8, and the server records the workload as `created`. It uses memory, although nothing of the spec runs yet. The start follows by itself, as a separate call to the guest (proposed).

**`create` prints the ID after step 2,** so it returns at once, even if every worker is busy. `--wait` makes it wait until the main containers run (proposed). `view` and `list` show what a `waiting` workload waits for.

### Warm pool

Because booting takes time, a worker keeps virtual machines ready before anybody asks (proposed):

- **They're alike in groups.** A group has one set of container images, one CPU architecture, one hypervisor, and one size (proposed). A workload with any other container image boots a machine of its own. For each group, the worker keeps at least one free machine, unless its configuration says otherwise. On macOS there's no pool (proposed), because each disk that arrives after the boot takes over a second.
- **A claim takes one out of the pool,** and the worker boots a replacement at once. Until then, nothing of any workload has run in the machine, so the claim fixes which workload it serves. Workers never return a machine to the pool, because processes, memory, and secrets of the workload could still be in it.
- **After 1 hour, a free machine is too old,** and the worker replaces it. That way, new images get into the pool.
- **They're for new workloads and for resumed workspaces.** An `exited` workload that starts again boots a machine of its own, because its disks have to be there at boot.
- **They don't take room on the worker.** The scheduler ignores them, and the worker gives them up when a workload needs their memory. Whether a machine in the pool would help isn't a reason to choose a worker either.
- **If no machine fits,** the worker boots one. That only takes longer.

## Start

`start` works from `created`, where `create` already does it by itself (proposed), and from `exited`. An `exited` workload first gets a new virtual machine (proposed). It's `waiting` again until its worker has room, and no other worker can take it, because the disks from the last run are there. Then a new supervisor boots on the same folder.

The proxy then runs the reconcile loop, with the order from [Workload model](model.md#containers). For each container, the proxy has the guest agent start it. Once the main containers run, the supervisor reports it and the state becomes `running`.

- **Init containers run after each boot** (proposed), so at each `start` of an `exited` workload, and as after a resume. An init container has to work when its own results are already there.
- **Containers keep their files.** The main process runs again on the same root filesystem.
- **`start --hold` runs `catatonit` in place of the main process** (proposed), for somebody who only wants to look at the files. Without use, afakt [stops the workload](../workspaces/suspend-and-resume.md#auto-suspend-delay) after 5 minutes (proposed). A launcher's [hold](launchers.md#a-hold) is something else: it delays the start.
- **A launcher can give a start another command** (proposed), for example for the next message to an agent. The record of that start has it, and the spec stays the same.
- **`start -c NAME`** starts one stopped container in a workload that runs.
- **`start -a`** connects to the output of the default container, and `-i` also to its input.
- **Each boot of a workload uses the same [set of VM images](vm-images.md#which-set-a-workload-gets)** (proposed), because the system disk only fits that one.

`run` is `create` and `attach` in one command. It returns the exit code of the default container. The codes 125 to 127 stand for a program that couldn't start, or a failure of afakt itself.

Before the main process starts, `run` connects to it (proposed). That way, the program has its input and the size of the terminal from the beginning.

| Flag of `run` | Effect |
| --- | --- |
| `-d` | Prints the ID and returns once the workload has started |
| `-i`, `-t` | Connects the input, or gives the program a terminal. A spec from a file has to set `stdin` or `tty` for that |
| `--rm` | Deletes the workload when the default container ends. A `job` with more than one main container completes first |

`afakt workload run --image REF -- make test` is the shortest way to run a command. It creates a new workload and streams its output, returning its exit code.

## Launches

A workload's main process can be any program, and an agent is one of them. An agent launch is a record of the agents layer, which creates an ordinary workload for it. [Agent execution](../agents/execution.md#from-the-agent-to-the-result) has the steps, and [What workloads offer to launchers](launchers.md) has the operations that it uses. [Launches that follow each other](../agents/execution.md#launches-that-follow-each-other) compares a new workload with a new start of the same one.

## Stop and pause

| Command | Effect | State afterwards |
| --- | --- | --- |
| `stop` | `TERM` to the main containers, then to the sidecars in reverse order. `KILL` for what's left after the grace period. Then the virtual machine stops, as after an [exit](#exit) | `exited`, with outcome `stopped` |
| `stop -c NAME` | The same for one container | Unchanged while another main container runs. After the last one, `exited` |
| `restart` | `stop`, then `start`, in a new virtual machine | `running` |
| `restart -c NAME` | Stops and starts one container in the running virtual machine | Unchanged |
| `kill` | A signal to all main processes and sidecars, `KILL` by default. `-s` picks another. The restart policy applies afterwards | Depends on the policy |
| `pause`, `unpause` | Freeze all processes in the containers, or let them go on | Unchanged. The condition `Paused` is true |

- **`stop` frees the memory and keeps the files.** The ID is still valid, and `start`, `logs`, and `diff` work. [Container processes](container-init.md#operations-on-an-ended-workload) has the whole list. Services of [add-ons](add-ons.md) such as Docker end too.
- **`stop` and `restart` refuse while a launcher [uses the workload alone](launchers.md#exclusive-use),** as the agents layer does for each launch. With `--force`, they work, and the launcher finds out how the workload ended. A restarted workload doesn't continue the launch.
- **The grace period** is `termination_grace` from the spec, 10 seconds by default, or `-t`. Neither can be more than 60 seconds (proposed).
- **`restart -c NAME`** raises `restart_count`, and ends the commands in that container.
- **`kill -s` takes** `INT`, `TERM`, `KILL`, `HUP`, and `WINCH`. With `--exec ID`, the signal goes to a command and not to a container.
- **`KILL` ends the whole container,** commands from `exec` included, because the kernel ends everything in it with its first process.
- **`pause` uses the [freezer](https://docs.kernel.org/admin-guide/cgroup-v2.html) of cgroups,** as Docker does. It also freezes commands in the container, and a new `exec` there fails with `container-paused`.
- **A paused workload still costs memory.** The virtual machine, the guest agent, the guest connection, and the clocks of the lease go on. The `idle_timeout` counts too.

These actions sound alike, and differ in what's left:

| Action | What's left | Who does it |
| --- | --- | --- |
| `pause` | Everything. The processes in the containers stand still, and the virtual machine runs | A person |
| Pausing the virtual machine | Everything, but nothing in it runs, the guest agent included | Only [quarantine](containment.md) |
| `stop` | All disks of the workload, on its host | A person, or afakt after a time without use |
| Suspending the workspace | The workspace and the home folder (packed and encrypted). The workload no longer exists | afakt. See [Suspend](../workspaces/suspend-and-resume.md#suspend) |

`pause` can't stop the virtual machine instead. The guest agent would stand still as well, and both ends of the guest connection would treat the session as broken. See [Supervision](supervision.md#unresponsive-guest).

These commands go through the guest, and a hostile guest can ignore them. For `stop`, as for `delete`, the supervisor then destroys the virtual machine when its timer runs out.

## Exit

When a main process ends, its container ends. If the restart policy requires it, afakt starts the container again in the same virtual machine. Once the last main container has ended permanently, the workload ends too:

1. The host reads the rest of the output, and stores it with the exit code.
2. Sidecars get `TERM`, in reverse order.
3. The guest sends `/output`, and the changes in the workspace: a patch, or without a repository [the archive of its files](../workspaces/contents.md#the-archive-of-the-files) (proposed). The supervisor writes them to the host, and nothing there reads what's in them. People can look at them later without a machine.
4. The guest ends its remaining processes, saves its disks, and answers. [VM init](vm-init.md#shutdown) has the order.
5. The supervisor destroys the virtual machine, writes down how the workload ended, and exits.
6. The workload is `exited`, with the outcome. Its disks stay on the host.
7. A `delete` or the end of its lease triggers termination. With `run --rm`, that happens at once.

- **Step 3 has at most 1 minute** (proposed), and the host has its own limit for the sizes. After a `stop`, it has only what's left of the stop, because [a stop ends the workload](../../../../../../requirements/command-line-tool/workload-commands/stop-workload.yaml) at most 10 seconds after its grace period. Step 4 comes out of the same time. The supervisor keeps some of it back for that step (proposed). What doesn't arrive counts as missing, and the record says so. The files themselves are still on the disks.
- **The host decides about the end,** because it has the restart policy. A guest that never reports the end of its command runs until its lease is over.
- **A guest that doesn't save in time** loses its virtual machine all the same. The workload is `exited` then too, and its record says that the save isn't confirmed (proposed). The next boot repairs the file systems from their journals. Files without a completed sync can be missing.
- **An `app` or `temporal-worker` workload** gets to `exited` in the same way if its policy isn't `always`.
- **An `empty` workload** has no command that could end. It gets there by a `stop`, or after a time without use.

**The exit code** of the whole workload is the one of the default container. `run` returns it, and `wait` prints it.

`active_deadline` counts from the worker's claim of the last `start`, so waiting doesn't use it up (proposed). After that time, the supervisor stops the workload, even without a connection to the worker or the server, and the outcome is `failed`.

### Wait

`wait` blocks until something has happened:

| Option | Waits until |
| --- | --- |
| `--for exited`, the default | The default container has ended. `-c NAME` picks another, and `--all` waits for all main containers. It then prints the exit code, with one line for each container |
| `--for ready` | The condition `ContainersReady` is true (proposed) |
| `--for terminated` | The workload is `terminated` |
| `--timeout TIME` | The time is over, at the latest |

In an `empty` workload, `--for exited` waits for a `stop` or the end of the lease.

## Disconnects

A terminal closes, a laptop with only `afakt` on it goes to sleep, or somebody kills `afakt`. What happens next depends on the command:

| Command | After a disconnect |
| --- | --- |
| `run` | The workload stops, as with `stop`. It's then `exited` and keeps its files |
| `run --rm` | afakt also deletes the workload (proposed) |
| `run -d`, or `run` after the detach keys | The workload goes on (proposed) |
| `exec` | The command goes on. `attach --exec` connects to it again |
| `shell` | Like `exec` |
| `attach`, `logs` | Only the viewer goes away |

The reason for the difference is what people expect. `run` stands for one command in the foreground, and closing the terminal means that nobody waits for it anymore. `exec` starts work in a workload that exists anyway.

- **The detach keys** are `ctrl-p ctrl-q`, and `--detach-keys` changes them.
- **The host notices the disconnect,** not the guest. With a server, that's the server, because it holds the client's stream. It sends the stop to the supervisor through the worker. With `--local`, the supervisor notices by itself.
- **After `run --rm --local`, the supervisor also deletes the folder,** as its last step (proposed). The `afakt` process that would do it has ended.
- **Sleep of the computer that runs the workload isn't a disconnect** (proposed). After it wakes, `run` goes on. With a server, the 30 seconds for the client only count while the server has a connection to the worker, because `afakt` and the workload may be on the same laptop.
- **A lost connection between the host's own processes isn't a disconnect.** When a worker restarts, `run` goes on. When the server restarts, `afakt` has 30 seconds to connect again before that counts as a disconnect (proposed).

## Lease

A lease limits the life of a workload. When the first of these runs out, afakt terminates it:

| Limit | Counts | Change it with |
| --- | --- | --- |
| `ttl`, the time to live | From the first claim by a worker, always. With `--local`, from creation | `update --ttl` |
| `idle_timeout` | From the last use | `update --idle-timeout` |

- **In use** means that a command from `exec` or `shell` or a main process runs, or that somebody has the editor open (proposed). A container with `hold` doesn't count, and neither does a paused or an `exited` workload. An app that waits for requests is in use, which leaves the `ttl` to end it.
- **The supervisor enforces both limits.** It keeps them on disk, and they work while the worker is down. A workload has no supervisor before its first boot, and none while it's `exited`. The server watches both limits then (proposed). With `--local`, nobody does: an `exited` workload only takes disk space there, and stays until a `delete`.
- **A `waiting` workload doesn't use up its lease.** A later wait doesn't stop the `ttl`, which goes on once it has begun.
- **In the code, the lease has no states of its own.** Users and launchers only see the state of the workload.
- **The lease generation** is a counter in the workload's record. It goes up at each boot, when a new worker takes over the workload, and at the termination. For each write that a guest causes, the database compares that number. It refuses an older one. That stops a worker that has lost its workload without noticing it.

## Termination

Use `delete` to terminate a workload. It also stops a running workload, along with everything in it. It doesn't ask for a confirmation, because it deletes only the workload that you name. In order:

1. The server sets the state to `terminating`. From here on, starts and commands can't get in.
2. The worker passes the request to the supervisor, which sets a timer. Then it sends the guest a request to shut down.
3. The workload ends as after an [exit](#exit): the processes in the guest end, and the guest saves its disks. Step 3 of that list isn't necessary for a discarded workspace. After the save, the guest answers. **The answer means that the files are safe.**
4. When the answer or the timer comes, the supervisor destroys the virtual machine.
5. The worker deletes the system and scratch disks, and the disks of a discarded workspace.
6. The server records the workload as `terminated`. A discarded workspace becomes `deleted`, and any other one `suspended` (proposed).

An `exited` workload has no virtual machine anymore, so steps 2 to 4 don't apply to it. A `waiting` one that has never run has no disks either, so it's `terminated` at once.

| Limit | Value |
| --- | --- |
| Grace period for the containers | `termination_grace` |
| Between `TERM` and `KILL` for the guest's own processes | 1 second (proposed) |
| The supervisor's timer | The grace period and 10 seconds (proposed) |
| For a guest that doesn't answer after a `delete` | 5 seconds (proposed) |

**After a `delete`, the grace period doesn't apply to a guest that doesn't answer.** After the request to shut down, the supervisor also calls [`health`](vm-control-api.md#clock-and-health). If no answer comes within 5 seconds, it destroys the virtual machine at once (proposed). An error counts as an answer. That way, a `delete` of a stuck workload takes less than 15 seconds. The normal timer applies when a limit of the lease runs out, because nobody waits for that end. On a busy computer, an honest guest can take longer than 5 seconds to answer, and would lose its workspace.

**A `delete` keeps the workspace, unless the caller adds `--discard`** (proposed). `run --rm` discards only a workspace that it created itself. With `--local`, all files go, with or without `--discard`. A termination that keeps the workspace is a suspend (proposed). The workload stops first, even while commands run, and the steps of a [suspend](../workspaces/suspend-and-resume.md#suspend) follow. Except for `quarantined`, that works from any state. afakt destroys the virtual machine even when the guest hasn't saved its disks in time. [Life of a workspace](../workspaces/index.md#life-of-a-workspace) says what that means for the workspace.

**When a limit runs out, the supervisor starts the termination itself** and tells the server. It keeps the workspace.

- Without a worker, the supervisor still ends the virtual machine. The next worker continues with the disks.
- With `--local`, the folder stays until a `delete`.

**The record stays.** It's how afakt answers what ran, with which image, and how it ended. `view` shows a `terminated` workload, and `list -a` includes it.

**`prune` terminates workloads at once:** all workloads of the caller in the current project whose main processes ended by themselves. A workload that somebody stopped stays (proposed). It asks first, unless there's `--yes`. `--filter` narrows the choice, and can occur more than once:

| Filter | Workloads |
| --- | --- |
| `until=TIME` | Those that are older |
| `type=TYPE` | Those of one type |
| `label=KEY=VALUE` | Those with the label |
| `state=running` | Also those that are `running`, such as a forgotten one for `shell`, except for those that a launcher [uses alone](launchers.md#exclusive-use). No other filter adds workloads |

The workspaces stay, as after a `delete`. With `--local`, all files go (proposed).

## Suspend and resume

For a workload, a suspend is a termination that keeps the workspace, and a resume is a new workload on disks that already exist. [Suspend and resume](../workspaces/suspend-and-resume.md) has the steps, the auto-suspend delay, and the disk generation. [Files after a suspend](../workspaces/suspend-and-resume.md#files-after-a-suspend) compares the files after a stop, a suspend, and a delete.

## View, list, and update

| Command | Shows or changes |
| --- | --- |
| `view` | The spec, the state and its outcome, the conditions, the lease, each container with its status and its effective [security level](security-presets.md), and the add-ons with their versions. `--execs` adds the running commands, and `--json` prints the record |
| `list` | One line for each workload that nobody has deleted, whatever its state: ID, name, type, state, image, count of running containers, age, and what's left of the lease. `-a` adds the `terminated` ones, `-q` prints only IDs, and `--filter` takes the same filters as `prune` |
| `update` | `--ttl` and `--idle-timeout`, `--restart` for the restart policy, and `-c NAME` with `--cpus` and `--memory` for the limits of a container |

**`update` never changes** the size of the virtual machine, the security settings, the add-ons, or the list of containers. These are final at `create`.

## Lost

A workload is `lost` when afakt can't tell anymore what's in the virtual machine, or the machine is gone. [Supervision](supervision.md) has the details.

| Cause | How afakt notices |
| --- | --- |
| The supervisor ended without writing down how | Its lock on the workload's folder is free, and the [record of the end](supervision.md#adoption) is missing. This only counts from `created` on. Before that, no command has run, and the worker prepares the workload again |
| The connection to the guest broke | The guest hasn't come back for 30 seconds |
| The guest rebooted (proposed) | It returns with another boot ID |
| The proxy or the hypervisor process ended | The supervisor sees it |
| The host failed | Its worker finds the free lock after a restart. If the host doesn't come back, somebody [removes the worker with its workloads](scheduling.md#commands-for-workers) (proposed) |
| A quarantine ended with a destroy | The supervisor did it |

- **`lost` is final.** afakt doesn't start the workload again by itself, because it can't tell which work already happened.
- **Its workspace is `lost` too,** if it's `attached` (proposed). [Workspace architecture](../workspaces/index.md#life-of-a-workspace) says why.
- **A silent worker alone doesn't make a workload `lost`.** It may still be working, and shows as unreachable. Only a person can end it, with [`delete --force`](scheduling.md#commands-for-workers) (proposed).
- **If a removed host comes back,** the server tells its worker so. The worker destroys the virtual machines that still run there, but keeps their disks. Then it registers as a new one (proposed).
- **The disks and logs stay until somebody deletes the workload,** when the host still has them. Neither a worker nor a later command removes them on its own (proposed).

## Compared with Docker

The commands work as in Docker, except for this. `kubectl` is further away: it has no `start`, `stop`, `pause`, or `kill`, and `rollout restart` creates new pods.

| Command | What's different in afakt |
| --- | --- |
| `create` | It also starts the workload (proposed), and can take a spec with more than one container |
| `run` | A lost connection stops the program. In Docker, it goes on |
| `start` | It boots a virtual machine, and also runs the init containers |
| `stop` | It has an order: main containers first, then sidecars. The virtual machine stops too |
| `kill` | `--exec` sends a signal to one command |
| `pause` | Nothing for a container. The virtual machine runs on |
| `wait` | Docker's command only waits for the end. `--for` can pick something else, such as `ready` |
| `delete`, `prune` | Docker has `rm`. In afakt, the record stays |
| `view`, `list` | Docker has `inspect` and `ps`. `list` has a line for each workload, and not for each container |
| `update` | It also changes the lease |

## Tests that have to pass

- `run --local --rm` boots a virtual machine and runs one command, and returns the command's exit code. It works alone, except that a start from afakt's private image needs the server.
- `list`, `logs`, `exec`, `stop`, `start`, and `delete` work on a local workload with one container and on one with two.
- When the command of a workload ends, afakt destroys its virtual machine within the time of a save, and `logs`, `diff`, and `wait` still work.
- After an end and a `start`, the ID, the files, and Docker's images are the same. The boot ID isn't.
- A worker that restarts finds an `exited` workload as `exited`, and not as `lost`.
- With a paused container, the guest agent still answers after more than 30 seconds, and `exec` works in another container.
- `create` prints the ID while every worker is busy. The workload is `waiting`, and its `ttl` hasn't begun.
- Of two calls that `start` the same `exited` workload at once, one gets `workload-busy`.
- A launch of another agent never gets the workload, even if it's `exited`. The agents layer checks that from its own records, as [new workload for another agent](../../../../../../requirements/server/other-agent-new-workload.yaml) requires.
- A guest refuses a disk with an older disk generation, and the server refuses a write with an older lease generation.

## In the first iteration

[Local workloads](../../../../manual/explanation/workloads/index.md) have a shorter life:

- **The commands are** `create`, `run`, `exec`, `shell`, `list`, `view`, and `delete`. `start`, `stop`, and `logs` wait for the new guest connection.
- **`create` also starts the container.** Without a command, `catatonit -P` keeps it open. When the main process of `create` or `run` exits with a status, the supervisor records it and asks the guest to save its disks before it stops the virtual machine. The workload is `exited` and keeps its files and status unless `run --rm` deletes it. New `exec` and `shell` calls refuse it from the exit record.
- **`delete` kills the virtual machine** without a shutdown, and deletes its folder. A record doesn't stay.
- **The lease has no limits.** A held workload can run until a `delete` or a restart of the computer.
- **Pausing, suspending, and launches** come later.
- **A local workload is** `running`, `exited`, `lost`, or `unknown`. The server has a table for its own workloads and can show one by ID, but it can't create one yet. For a start, it takes a stop from the owner, and a claim, the outcome, and the end from a worker. No worker sends a claim yet. A claim moves a workload to `provisioning`, and the server doesn't move it on at the end of the start yet. A [removal of a worker](../../../../manual/reference/commands/afakt/afakt-worker-remove.1.md) with `--force` marks its workloads as `lost`, with the reason `unconfirmed`.

## Open questions

- **Does an ended workload start again under the same ID, on all its disks?** Recommendation: yes, as described. `exec` after the end then only takes a `start`, and `/tmp` and installed packages are still there. The other choice is to end the workload for good and continue the workspace in a new one. That's one way less to continue, but it loses those files, and a local workload has no workspace resource to continue with.
- **When does a workload count as in use?** Recommendation: as [Lease](#lease) proposes, because neither the idle timeout nor a suspend then ends a program that somebody started on purpose.
- **Is quarantine a state or a condition?** Recommendation: a state, as proposed under [States](#states). Each change of a workload looks at the state first, so nothing can start in one that's in quarantine.
- **Do `kill` and `pause` need a Temporal workflow?** Recommendation: no, for containers. They should work at once. Only `unpause` waits for its audit record, because the others take something away. Ending or pausing the virtual machine always goes through the worker.
- **Which labels can a filter find?** `prune` and `list` filter by label, but the spec has no field for labels yet. Recommendation: add `labels` to the spec together with the filter.
- **What does the server call the end of a workload in its API?** Recommendation: `terminate`, like the states. The command stays `delete`, as people know it from Docker and Kubernetes.
