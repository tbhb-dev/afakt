---
type: Architecture
title: Workload lifecycle
description: The states of a workload, the commands and events that move it between them, how its lease ends it, how suspending keeps its files, and what each step keeps or drops.
x-afakt-id: 01mag7azrse4ra5pqpesrtrr8e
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
sidebar: {order: 2}
x-afakt-paths:
  - internal/domain/workload/
  - internal/workflow/
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-keeps-workspace.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-removes-files.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/remove-ended.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/run-command/run-like-create.yaml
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
- **Files can stay without a workload.** The workspace is a resource of its own. Suspending saves it, and a new workload continues with it, also on another host.

## States

![A workload starts in provisioning. create moves it to created. A start or a resume moves it to idle, and a launch moves it to busy, both also from created. From idle, it moves to exited after a stop or because its main processes ended, and from busy when the launch ends. A start or a launch moves it from exited back to provisioning. From provisioning, created, idle, busy, and exited, a termination moves it to terminating, and then to terminated. A suspend does the same from exited.](./lifecycle.d2)

| State | Meaning | What runs |
| --- | --- | --- |
| `provisioning` | A worker has the workload, and prepares its virtual machine and its disks | The virtual machine, after a while |
| `created` | All containers exist, except for the main container of an `agent` workload. No main process has started | The virtual machine and the add-ons |
| `idle` | Started, without a launch | The containers |
| `busy` | Started for a launch of its agent | The containers. The launch is the main process |
| `exited` | The main processes have ended and don't start again | Nothing. The disks are on the host |
| `terminating` | A termination or a suspend is under way | Less and less |
| `terminated` | Ended as planned. Final | Nothing |
| `quarantined` | Cut off, because an attacker may control it (proposed). See [Containment](containment.md) | Nothing. afakt has paused the virtual machine |
| `lost` | Ended without a plan. Final | Nothing |

- **`idle` doesn't mean that nothing happens.** An app that serves requests is `idle` too, because the state only says that no launch runs. The command line shows `idle` and `busy` as `running`. [Open questions](#open-questions) proposes one state for both.
- **A launch can only claim a workload that belongs to its agent.** A workload serves one agent, or no agent at all, from its creation to its end. For a machine from the [warm pool](#warm-pool), that's fixed when the workload claims it (proposed). Another agent needs a new workload, which can take over the workspace. That requires `create` to name the agent if a launch comes later (proposed). See [Workload identity](identity.md#from-the-workload-to-the-server).
- **Any state except `terminated` can turn into `lost`,** and each one with a virtual machine into `quarantined`. The diagram leaves both states out.
- **`quarantined` ends in one of two ways.** When afakt destroys the virtual machine, the workload is `lost`, with the reason `quarantined`. When an operator accepts the risk and lifts the quarantine, it returns to its earlier state. A `busy` one then stops and is `exited`, because its launch has ended.
- **A failed `start` leads back to `exited`** (proposed), with the reason. If a workload fails before ever reaching `created`, afakt terminates it.
- **After a failed start, the disks stay if they have files from an earlier boot** (proposed). afakt changes nothing on them, and the next `start` checks them again. New disks have nothing to lose, so afakt never uses them again. After a failed [resume](#resume), only the copy goes, and the stored disks stay.

`exited` also has an outcome:

| Outcome | Cause |
| --- | --- |
| `succeeded` | All main containers ended with exit code 0 |
| `failed` | One of them ended with another code, a plain init container failed, or the active deadline passed. For the deadline, the reason is `deadline-exceeded` |
| `stopped` | Somebody used `stop`, or nobody used the workload anymore. See [Suspend and resume](#suspend-and-resume) |

### Uses of the `terminated` state

The word is common for the end of something, so two items have a state with this name. These pages always say which one they mean:

| Whose state | Meaning of `terminated` | What still exists |
| --- | --- | --- |
| The workload's | It ended as planned. Final | Its record, and the workspace unless somebody discarded it |
| A container's, in the [status](model.md#status) | Its main process has ended. Not final, because a restart or a `start` makes it `running` again | The container's files |

An `exited` workload shows the difference best. All its main containers are `terminated`, and the workload isn't, because it can start again.

### Changing the state

The state is a column of the workload's record. Each change is an update that also checks the old state, and of two processes that try at once, only one succeeds. A launch, for one, claims its workload with this statement:

```sql
UPDATE workloads
SET state = CASE state WHEN 'created' THEN 'busy' ELSE 'provisioning' END,
    updated_at = now()
WHERE id = ? AND state IN ('created', 'exited') AND agent_id = ?
```

The condition on the agent is a proposal. If the update doesn't match a row, the launch can't have the workload:

- **If the workload isn't free,** the error is `workload-busy`.
- **If it belongs to another agent, or to none,** waiting doesn't help. The error says that the launch needs a new workload (proposed).

A transaction that touches a workload and its launches updates the workload first. With the same order everywhere, two of them can't block each other. For each workload, the database allows one live launch.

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
| `create`, `start`, `stop`, `restart`, `delete`, `update`, `prune` | A [Temporal](https://docs.temporal.io/) workflow for the workload, the worker, the control socket | They change the spec or end something. A crash of the server halfway must not lose them, and each leaves a record of the change |
| `exec`, `shell`, `attach`, `logs`, `stats`, `top`, `fs`, `diff`, `wait`, `port`, `debug` | The supervisor connection | They only read, or send data back and forth |
| `kill`, `pause`, `unpause` | The supervisor connection, after the audit record (proposed) | They work at once and don't change the spec |
| Destroying or pausing the virtual machine | The worker, the control socket | The proxy reads what arrives on the supervisor connection, and a guest could control the proxy |
| `view`, `list`, and for an `exited` workload `wait`, `logs`, and `diff` | The server's own records, and what the host has stored | They work without the virtual machine. [Container processes](container-init.md#operations-on-an-ended-workload) lists what else does |

`run` is a `create` with an `attach`, or a launch (proposed). [Network ingress](network-ingress.md) has the paths of `preview` and `editor`.

With `--local`, `afakt` uses the control socket for everything. The flags and the output are the same. `preview` and `editor` need a server.

In the API, most of these are `POST /workloads/{id}/VERB`, with the verb of the command: `start`, `stop`, `restart`, `kill`, `pause`, `unpause`, and `wait`. For `delete`, the verb is `terminate` (proposed), because the record stays. A container has the path `/workloads/{id}/containers/{name}`, with `/top`, `/stats`, `/changes`, and `/files` below it. [Command execution](command-execution.md#routes-and-permissions) has the routes for `attach` and `logs`.

## Create

`create` prepares everything, and then [starts](#start) the workload (proposed). An `agent` workload waits for its launch instead.

**What to run** comes from one of these:

| Input | Result |
| --- | --- |
| `-f FILE` | The spec in the file (YAML or JSON) |
| `--template NAME`, or `NAME@VERSION` | The spec from a [template](model.md#templates). Other flags override its fields |
| `--image REF`, and a command after `--` | A workload with one container |

Without `--type`, a workload with a command is a `job`, and one without is `empty`. Other flags set single fields: `--name`, `--repo` with `--ref`, `--ttl`, `--idle-timeout`, `--restart`, `--cpus`, `--memory`, and `--security`. `--addon NAME` can occur more than once.

`--agent ID` names the agent that the workload belongs to (proposed). It's in the workload's record and not in the spec, because different agents can use the same template. When afakt creates a workload for a launch, it sets the agent itself.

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

The supervisor reports the end of step 7, and the server records the workload as `created`. It uses memory, although nothing of the spec runs yet. The start follows by itself, as a separate call to the guest (proposed). In an `agent` workload, the main container is missing until the launch, because its command comes from there (proposed). `create` prints the ID after step 2, and `--wait` makes it wait until the main containers run, or until step 7 for an `agent` workload (proposed).

### Warm pool

Because booting takes time, a worker keeps virtual machines ready before anybody asks (proposed):

- **They're alike in groups.** A group has one set of container images, one CPU architecture, one hypervisor, and one size (proposed). A workload with any other container image boots a machine of its own. For each group, the worker keeps at least one free machine, unless its configuration says otherwise. On macOS there's no pool (proposed), because each disk that arrives after the boot takes over a second.
- **A claim takes one out of the pool,** and the worker boots a replacement at once. Until then, nothing of any workload has run in the machine, so the claim fixes which agent it serves. Workers never return a machine to the pool, because processes, memory, and secrets of the workload could still be in it.
- **After 1 hour, a free machine is too old,** and the worker replaces it. That way, new images get into the pool.
- **They're for new workloads and for resumed workspaces.** An `exited` workload that starts again boots a machine of its own, because its disks have to be there at boot.
- **They count against what the worker can run,** as machines with a workload do.
- **If no machine fits,** the worker boots one. That only takes longer.

### Filling the workspace

The guest mounts the workspace and home disks. It fetches the commit, checks it out, and answers. After the answer it runs the repository's own setup script and sends a report at the end.

| Limit | Value |
| --- | --- |
| Until the answer | 10 minutes, or up to 1 hour if the caller asks |
| Until the report | The limit of the setup script, and 5 minutes |

- **When this step fails or runs out of time, afakt destroys the virtual machine.** Nobody knows what's on its new disks, so afakt never uses them again. Another try gets a new machine and empty disks.
- **A failed setup script alone doesn't count as a failure.** The report says so, and the workload goes on. A person or an agent can often repair the setup.

## Start

`start` works from `created`, where `create` already does it by itself (proposed), and from `exited`. An `exited` workload first gets a new virtual machine (proposed): the worker starts a new supervisor on the same folder, and that boots with the disks from the last run. The host stays the same, because the disks are there.

The proxy then runs the reconcile loop, with the order from [Workload model](model.md#containers). For each container, the proxy has the guest agent start it. Once the main containers run, the supervisor reports it and the state becomes `idle`, or `busy` with a launch.

- **Init containers run after each boot** (proposed), so at each `start` of an `exited` workload, and as after a resume. An init container has to work when its own results are already there.
- **Containers keep their files.** The main process runs again on the same root filesystem.
- **`start --hold` runs `catatonit` in place of the main process** (proposed), for somebody who only wants to look at the files. An `agent` workload has no command of its own, so without a launch it only starts that way. It's `idle` then, and a launch can't claim it: it gets `workload-busy` until a `stop`, or until afakt [stops the workload](#suspend-and-resume) after 5 minutes without use (proposed).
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

**A launch is one run of an agent, and one run of the workload's command.** The program that runs the agent is the main process of the workload's main container. When it ends, the launch has ended, and the workload is `exited`. That's the same for an agent that works on one task alone, and for one that a client controls through the [Agent Client Protocol](vm-control-api.md#program-of-an-agents-session).

1. The launch creates a workload, or claims one of its agent that's `created` or `exited`.
2. The virtual machine boots, unless it's there already.
3. The guest agent writes `/input` and `/context`.
4. It creates the main container with the command, the user, the variables, and the port list of this launch, and starts it.
5. When the program ends, the workload is `exited`. The host has its output, the changes in the workspace, and `/output`.

**Launches that follow each other** have two ways. Both keep the workspace and the home folder:

| | A new workload each time | A new start of the same workload |
| --- | --- | --- |
| Also kept | Nothing | `/tmp`, scratch volumes, changes to the root filesystem, and Docker's images |
| Time to start | A claim from the warm pool, or a boot. A suspended workspace also has to be unpacked, which took 1.4 to 3.2 seconds for a typical one | A boot |
| Host | Any with the same CPU architecture | The one with the disks |
| Agent | Any that may use the workspace | The same one |

**afakt starts the same workload again until the workspace becomes `suspended`,** and after that creates a new one (proposed). With the delay in [Suspend and resume](#suspend-and-resume), that's for 5 minutes after a launch. Either way, no process of one launch still runs in the next, because the virtual machine is new.

**A running agent can take more than one message.** Between two of them, its program waits, and the workload stays `busy` and keeps its memory. After 5 minutes without a message, the server closes the program's input, and the program exits (proposed). It waits longer while somebody has a [preview](network-ingress.md#states) or the editor of the workload open. The next message is a new launch, which loads the conversation from the home folder.

An agent that somebody starts by hand, in a `shell` of an `empty` workload, is a command like any other. It isn't a launch.

## Stop and pause

| Command | Effect | State afterwards |
| --- | --- | --- |
| `stop` | `TERM` to the main containers, then to the sidecars in reverse order. `KILL` for what's left after the grace period. Then the virtual machine stops, as after an [exit](#exit) | `exited`, with outcome `stopped` |
| `stop -c NAME` | The same for one container | Unchanged while another main container runs. After the last one, `exited` |
| `restart` | `stop`, then `start`, in a new virtual machine | `idle` |
| `restart -c NAME` | Stops and starts one container in the running virtual machine | Unchanged |
| `kill` | A signal to all main processes and sidecars, `KILL` by default. `-s` picks another. The restart policy applies afterwards | Depends on the policy |
| `pause`, `unpause` | Freeze all processes in the containers, or let them go on | Unchanged. The condition `Paused` is true |

- **`stop` frees the memory and keeps the files.** The ID is still valid, and `start`, `logs`, and `diff` work. [Container processes](container-init.md#operations-on-an-ended-workload) has the whole list. Services of [add-ons](add-ons.md) such as Docker end too.
- **`stop` refuses while a launch runs,** unless the caller adds `--allow-busy`. The launch then ends as cancelled. `restart` isn't possible for a launch, because that takes a new one.
- **The grace period** is `termination_grace` from the spec, 10 seconds by default, or `-t`. Neither can be more than 60 seconds (proposed).
- **`restart -c NAME`** raises `restart_count`, and ends the commands in that container.
- **`kill -s` takes** `INT`, `TERM`, `KILL`, `HUP`, and `WINCH`. With `--exec ID`, the signal goes to a command and not to a container.
- **`KILL` ends the whole container,** commands from `exec` included, because the kernel ends everything in it with its first process.
- **`pause` uses the [freezer](https://docs.kernel.org/admin-guide/cgroup-v2.html) of cgroups,** as Docker does. It also freezes commands and launches in the container, and a new `exec` there fails with `container-paused`.
- **A paused workload still costs memory.** The virtual machine, the guest agent, the guest connection, and the clocks of the lease go on. The `idle_timeout` counts too.

These actions sound alike, and differ in what's left:

| Action | What's left | Who does it |
| --- | --- | --- |
| `pause` | Everything. The processes in the containers stand still, and the virtual machine runs | A person |
| Pausing the virtual machine | Everything, but nothing in it runs, the guest agent included | Only [quarantine](containment.md) |
| `stop` | All disks of the workload, on its host | A person, or afakt after a time without use |
| Suspending the workspace | The workspace and the home folder (packed and encrypted). The workload no longer exists | afakt. See [Suspend](#suspend) |

`pause` can't stop the virtual machine instead. The guest agent would stand still as well, and both ends of the guest connection would treat the session as broken. See [Supervision](supervision.md#unresponsive-guest).

These commands go through the guest, and a hostile guest can ignore them. For `stop`, as for `delete`, the supervisor then destroys the virtual machine when its timer runs out.

## Exit

When a main process ends, its container ends. If the restart policy requires it, afakt starts the container again in the same virtual machine. Once the last main container has ended permanently, the workload ends too:

1. The host reads the rest of the output, and stores it with the exit code.
2. Sidecars get `TERM`, in reverse order.
3. The guest sends changes in the workspace and `/output` (proposed). The supervisor writes them to the host, and nothing there reads what's in them. People can look at them later without a machine.
4. The guest ends its remaining processes, saves its disks, and answers. [VM init](vm-init.md#shutdown) has the order.
5. The supervisor destroys the virtual machine, writes down how the workload ended, and exits.
6. The workload is `exited`, with the outcome. Its disks stay on the host.
7. A `delete` or the end of its lease triggers termination. With `run --rm`, that happens at once.

- **Step 3 has 1 minute** (proposed), and the host has its own limit for the sizes. What doesn't arrive is missing, and the record says so. The files themselves are still on the disks.
- **The host decides about the end,** because it has the restart policy. A guest that never reports the end of its command runs until its lease is over.
- **A guest that doesn't save in time** loses its virtual machine all the same. The workload is `exited` then too, and its record says that the save isn't confirmed (proposed). The next boot repairs the file systems from their journals. Files without a completed sync can be missing.
- **An `app` or `temporal-worker` workload** gets to `exited` in the same way if its policy isn't `always`.
- **An `empty` workload** has no command that could end. It gets there by a `stop`, or after a time without use.

**The exit code** of the whole workload is the one of the default container. `run` returns it, and `wait` prints it.

`active_deadline` counts from the last `start` (proposed). When it passes, afakt stops the workload, and the outcome is `failed`.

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
| `ttl`, the time to live | From creation, always | `update --ttl` |
| `idle_timeout` | From the last use | `update --idle-timeout` |

- **In use** means that a launch, a command from `exec` or `shell`, or a main process runs, or that somebody has the editor open (proposed). A container with `hold` doesn't count, and neither does a paused or an `exited` workload. An app that waits for requests is in use, which leaves the `ttl` to end it.
- **The supervisor enforces both limits.** It keeps them on disk, and they work while the worker is down. A workload has no supervisor before its first boot, and none while it's `exited`. The server watches both limits then (proposed). With `--local`, nobody does: an `exited` workload only takes disk space there, and stays until a `delete`.
- **In the code, the lease has no states of its own.** Users and launches only see the state of the workload.
- **The lease generation** is a counter in the workload's record. It goes up at each boot, when a new worker takes over the workload, and at the termination. For each write that a guest causes, the database compares that number. It refuses an older one. That stops a worker that has lost its workload without noticing it.

## Termination

Use `delete` to terminate a workload. It also stops a running workload, along with everything in it. It doesn't ask for a confirmation, because it deletes only the workload that you name. In order:

1. The server sets the state to `terminating`. From here on, launches and commands can't get in.
2. The worker passes the request to the supervisor, which sets a timer. Then it sends the guest a request to shut down.
3. The workload ends as after an [exit](#exit): the processes in the guest end, and the guest saves its disks. Step 3 of that list isn't necessary for a discarded workspace. After the save, the guest answers. **The answer means that the files are safe.**
4. When the answer or the timer comes, the supervisor destroys the virtual machine.
5. The worker deletes the system and scratch disks, and the disks of a discarded workspace.
6. The server records the workload as `terminated`. A discarded workspace becomes `deleted`, and any other one `suspended` (proposed).

An `exited` workload has no virtual machine anymore, so steps 2 to 4 don't apply to it.

| Limit | Value |
| --- | --- |
| Grace period for the containers | `termination_grace` |
| Between `TERM` and `KILL` for the guest's own processes | 1 second (proposed) |
| The supervisor's timer | The grace period and 10 seconds (proposed) |

**A `delete` keeps the workspace, unless the caller adds `--discard`** (proposed). `run --rm` discards only a workspace that it created itself. With `--local`, all files go, with or without `--discard`. A termination that keeps the workspace is a suspend (proposed). The workload stops first, even while commands run, and the steps of a [suspend](#suspend) follow. Except for `quarantined`, that works from any state. afakt destroys the virtual machine even when the guest hasn't saved its disks in time, and then the workspace is `lost`.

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
| `state=idle` | Also those that are `idle`, such as a forgotten one for `shell`. No other filter adds workloads |

The workspaces stay, as after a `delete`. With `--local`, all files go (proposed).

## Suspend and resume

An `exited` workload doesn't use memory, but its disks take up space on one host, and only that host can start it. Suspending the workspace packs and stores the files, then terminates the workload. Resuming creates a new workload on the same workspace, which can happen days later and on another host. As with a suspended Kubernetes [Job](https://kubernetes.io/docs/concepts/workloads/controllers/job/#suspending-a-job), what ran is gone, and nothing keeps its memory. Here, though, the files stay.

The workspace has states of its own:

| State of the workspace | Meaning |
| --- | --- |
| `preparing` | afakt gets its image and makes its disks |
| `attached` | A workload has its disks, also an `exited` one |
| `suspending`, `resuming` | On the way |
| `suspended` | No workload has it. Its disks are in storage |
| `deleted` (proposed) | Somebody deleted it. Final |
| `lost` | Its files no longer exist. Final, unless an operator restores an older copy |

**afakt suspends a workspace 5 minutes after the last use of its workload.** This time is the auto-suspend delay. It depends on the workload:

| Workload | What happens after 5 minutes |
| --- | --- |
| `exited`, of the type `agent` or `empty` | The server suspends the workspace |
| `idle`, and its main container has `hold` | The supervisor stops the workload first, as with `stop`. Then the server suspends the workspace |
| `exited`, of another type | Nothing. A person may want to `start` it again, with everything on its scratch disk. Only the lease ends it |
| With a main process or a launch that runs, or paused | Nothing |

- **A command from `exec` or `shell` is a use** (proposed), even after a disconnect. Another use is an [editor](network-ingress.md#end-of-the-editor) that somebody has open. Each delays the stop for as long as it's there, leaving only the `ttl` to end the workload.
- **The supervisor measures the time while the virtual machine runs,** because it knows which commands run. It refuses new ones from the moment when it stops the workload. The server measures the time when the workload is `exited` (proposed).
- **With `--local`,** nothing suspends, because there's no workspace resource. The `idle_timeout` is the only limit of that kind.

### Suspend

A suspend starts when the virtual machine is gone. The guest saved the disks at the [end of the workload](#exit) and raised their generation then, so the rest is work for the host:

| Step | Workspace | Workload |
| --- | --- | --- |
| 1. The server stops new launches and starts, in one transaction | `attached` to `suspending` | `exited` to `terminating` |
| 2. The worker compresses, encrypts, and stores the disks | | |
| 3. The server records the new generation | `suspending` to `suspended` | `terminating` to `terminated` |
| 4. The worker deletes all disks of the workload | | |

- **A suspend can't fail halfway and leave a workload without its disks.** If the worker crashes, the plain disks are still there, and the next worker repeats step 2 (proposed).
- **Nothing has to mount a disk again,** because no guest takes part. A disk that the guest couldn't unmount shows at the end of the workload already, and not here.
- **afakt doesn't suspend by itself after a save that isn't confirmed** (proposed), because the disks may need a repair. A new `start` repairs them, and the next end confirms the save. If the lease ends first, the workspace is `lost`.

[VM disks](vm-disks.md) describes the stored format and the encryption.

**The disk generation** is a second counter, on the workspace. Each confirmed save raises it by one, so each end of a workload does. The number is also in a file on the disk. At the next boot, the guest compares the two, and refuses an old copy of a disk. It has nothing to do with the lease generation. afakt keeps the stored disks of the last suspend until the next one replaces them.

### Resume

1. In one transaction, the server moves the workspace from `suspended` to `resuming` and creates a workload with a new ID.
2. A worker gets the disks and checks them against the record before it decrypts them. The server prefers the worker that still has a copy. Otherwise, another one with the same CPU architecture fetches them from the server's registry.
3. It claims a virtual machine from the warm pool, and the supervisor attaches a copy of the disks. If none fits, the supervisor boots one with them. The image digest is the one from before the suspend, never a newer one, because the saved files only make sense on top of it.
4. Before it mounts anything, the guest checks the generation. Then it mounts the disks. It doesn't run the setup script again.
5. Once the add-ons are ready, the proxy has the guest agent create the containers from the stored spec (proposed), with the command of the launch if there is one.
6. As after a `start`, the proxy runs the reconcile loop (proposed). Init containers run again, because the virtual machine is new.
7. Now the server records the workspace as `attached`, and the workload as `busy` with the launch, which starts. Without a launch, the workload is `idle`, and afakt then holds an `agent` workload open as with `start --hold` (proposed).

The database allows one live workload for each workspace. If two people resume the same one, the second gets `workload-busy`.

| Failure | Result |
| --- | --- |
| Something fails before step 7 | afakt terminates the new workload. The workspace is `suspended` again, at the same generation. The stored disks haven't changed, because the guest had a copy (proposed) |
| None of the workers and no registry has the disks | The workspace is `lost` |
| No worker has the right architecture | The error is `platform-mismatch`, and the workspace is still `suspended` |

## Files

| Path | Disk | `exited`, then `start` | Suspend and resume | `delete` |
| --- | --- | --- | --- | --- |
| `/workspace`, `/output` | Workspace | Kept | Kept | Kept without `--discard` |
| The home folder | Home | Kept | Kept | Kept without `--discard` |
| Scratch volumes | Scratch | Kept | Start again from the image | Gone |
| `/tmp`, `/var/tmp` | Scratch | Kept | Empty | Gone |
| Changes to a container's root, such as an installed package | Scratch | Kept | Gone | Gone |
| Docker's images and containers | Scratch | Kept, but the containers have stopped | Gone | Gone |
| `/input`, `/context` | System | Kept until the next launch replaces them | Gone | Gone |
| Logs of commands from `exec` | System | Gone (proposed) | Gone | Gone |
| `/run`, `/dev/shm`, and processes | Memory | Gone | Gone | Gone |
| Logs of main processes | On the host | Kept | Kept for a while | Kept for a while |

A restart of one container in a running virtual machine keeps all this except `/run`, `/dev/shm`, and the processes of that container.

With `--local`, there's no workspace resource, and `delete` removes all files.

## View, list, and update

| Command | Shows or changes |
| --- | --- |
| `view` | The spec, the state and its outcome, the conditions, the lease, each container with its status and its effective [security level](security-presets.md), and the add-ons with their versions. `--execs` adds the running commands, and `--json` prints the record |
| `list` | One line for each running workload: ID, name, type, state, count of running containers, age, and what's left of the lease. `-a` adds those that aren't running, `-q` prints only IDs, and `--filter` takes the same filters as `prune` |
| `update` | `--ttl` and `--idle-timeout`, `--restart` for the restart policy, and `-c NAME` with `--cpus` and `--memory` for the limits of a container |

**`update` never changes** the size of the virtual machine, the security settings, the add-ons, or the list of containers. These are final at `create`.

## Lost

A workload is `lost` when afakt can't tell anymore what's in the virtual machine, or the machine is gone. [Supervision](supervision.md) has the details.

| Cause | How afakt notices |
| --- | --- |
| The supervisor ended without writing down how | Its lock on the workload's folder is free, and the [record of the end](supervision.md#adoption) is missing |
| The connection to the guest broke | The guest hasn't come back for 30 seconds |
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
- Of two launches that claim the same workload at once, one gets `workload-busy`.
- A launch of another agent never gets the workload, even if it's `exited`. A workload without an agent never gets a launch.
- A guest refuses a disk with an older disk generation, and the server refuses a write with an older lease generation.

## In the first iteration

[Local workloads](../../../../manual/explanation/workloads/index.md) have a shorter life:

- **The commands are** `create`, `run`, `exec`, `shell`, `list`, `view`, and `delete`. `start`, `stop`, and `logs` wait for the new guest connection.
- **`create` also starts the container.** Without a command, `catatonit -P` keeps it open. When the main process of `create` or `run` exits with a status, the supervisor records it and asks the guest to save its disks before it stops the virtual machine. The workload is `exited` and keeps its files and status unless `run --rm` deletes it. New `exec` and `shell` calls refuse it from the exit record.
- **`delete` kills the virtual machine** without a shutdown, and deletes its folder. A record doesn't stay.
- **The lease has no limits.** A held workload can run until a `delete` or a restart of the computer.
- **Pausing, suspending, and launches** come later.
- **A local workload is** `running`, `exited`, `lost`, or `unknown`. The `workloads` table already allows the states of this page, except `quarantined`, but no code writes to it.
- **The `workspaces` table has older names for some states:** `parking`, `parked`, and `released`. It refuses `suspending`, `suspended`, and `deleted`.

## Open questions

- **Does an ended workload start again under the same ID, on all its disks?** Recommendation: yes, as described. `exec` after the end then only takes a `start`, and `/tmp` and installed packages are still there. The other choice is to end the workload for good and continue the workspace in a new one. That's one way less to continue, but it loses those files, and a local workload has no workspace resource to continue with.
- **Do `idle` and `busy` become one state, `running`?** A launch doesn't wait in a running workload anymore. The difference only says whether an agent works in it. The launch's own record says that too. Recommendation: yes. `exec` still needs `--allow-busy` during a launch.
- **When does an agent's program end that waits for the next message?** The workload keeps its memory until then. Recommendation: after 5 minutes, as with the auto-suspend delay. The price is a boot before the next answer. Nobody has measured how often people come back later than that.
- **Which way does the next launch of an agent take?** Recommendation: start the same workload again while it's there. After that, create a new workload, as in [Launches](#launches). A new workload each time would be simpler, and would pack and unpack the disks for each message that comes a little late.
- **Which command deletes a workspace?** Recommendation: `afakt workspace delete`, which refuses while a launch runs. For a workload that still exists, `delete --discard` does both.
- **How long does afakt keep the disks of a suspended workspace?** Recommendation: until somebody deletes the workspace. A limit can come later, once there are numbers on their size.
- **When does a workload count as in use?** Recommendation: as [Lease](#lease) proposes, because neither the idle timeout nor a suspend then ends a program that somebody started on purpose.
- **Is quarantine a state or a condition?** Recommendation: a state, as proposed under [States](#states). A launch claims its workload by the state, so it can't get into a workload in quarantine.
- **How does a workload get its agent?** A launch can only use a workload of its own agent, so `create` must know the agent at creation. Recommendation: `--agent` on `create`, as proposed under [Create](#create). Without it, the workload never takes a launch.
- **Do `kill` and `pause` need a Temporal workflow?** Recommendation: no, for containers. They should work at once, and the audit record comes first. Ending or pausing the virtual machine always goes through the worker.
- **Which labels can a filter find?** `prune` and `list` filter by label, but the spec has no field for labels yet. Recommendation: add `labels` to the spec together with the filter.
- **What does the server call the end of a workload in its API?** Recommendation: `terminate`, like the states. The command stays `delete`, as people know it from Docker and Kubernetes.
