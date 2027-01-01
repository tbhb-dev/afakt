---
type: Architecture
title: Workload lifecycle
description: The commands and events that move a workload and its instances on, how a lease ends an instance, and how afakt deletes a workload.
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T16:42:00Z"
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T20:20:00Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 2}
x-afakt-paths:
  - internal/domain/workload/
  - internal/app/workload/
  - internal/modules/workloads/internal/domain/
  - api/workloads/v1/
  - internal/httpapi/workloads/
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-keeps-workspace.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-removes-files.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-stuck.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/remove-ended.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/run-command/run-new-workload.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/same-as-server.yaml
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

A workload is the lasting place for a piece of work. Each of its boots is an instance, which runs the containers in a virtual machine and ends when they do. This page follows them from `create` to the workload's deletion, with what moves them on and what's left afterwards. [Workloads and instances](instances.md) has the objects and their phases, and [Workload model](model.md) defines the terms.

Most of the design follows from these rules:

- **The command sets how long it runs.** It runs as PID 1 of its container. When a workload's command has ended, its container and its virtual machine stop, and the files stay. No memory is in use then.
- **A virtual machine boots once.** Each [instance](instances.md#workload-and-instance) gets a new one, with the disks of its workload.
- **Files stay with their workload** until somebody deletes it, or [their time runs out](storage.md#deletion-by-age). A [snapshot](snapshots.md) copies them.

## States

An instance and its workload each have a phase, and [Phases](instances.md#phases) lists both.

- **`Running` doesn't say what for.** Only whoever created the workload knows whether an agent, a test, or an app runs in it.
- **The workload's record has no agent.** The agents layer keeps in its own records of launches which agent may use a workload. [One principal for each boot](../agents/identity.md#one-principal-for-each-boot) has the rule. Another agent gets a new workload, which can [start from a snapshot](snapshots.md#starting-from-one) of the first one.
- **An instance that hasn't ended can turn into `Lost`,** and one with a virtual machine into `Quarantined`.
- **A `Quarantined` instance keeps its room on the worker,** as long as its virtual machine exists.
- **`Quarantined` ends in one of two ways.** When afakt destroys the virtual machine, the instance is `Lost`, with the reason `Quarantined`, and the workload is `Blocked`. When an operator accepts the risk and lifts the quarantine, the instance returns to its earlier phase. If an agent launch ran in it, the agents layer has already ended that launch and now ends the instance.
- **If an instance fails before its main process runs,** the workload [tries again](instances.md#starting-and-stopping).
- **After such a failure, the disks stay if they have files from an earlier instance** (proposed). afakt changes nothing on them, and the next instance checks them again.
- **A failed copy or clone of a disk ends the instance as `Failed`,** with a reason from [the first instance](../workspaces/volume.md#the-first-instance-only). The workload stays until [its retention time](storage.md#deletion-by-age).

An ended instance also has an outcome:

| Phase | Cause |
| --- | --- |
| `Succeeded` | All main containers ended with exit code 0 |
| `Failed` | One of them ended with another code, a plain init container failed, or the active deadline passed. For the deadline, the reason is `DeadlineExceeded` |

### Uses of the `Terminated` state

The word is common for the end of something, so two items have a state with this name. These pages always say which one they mean:

| Whose state | Meaning of `Terminated` | What still exists |
| --- | --- | --- |
| The workload's | A delete finished. A request or a time limit started it. Final | Its record |
| A container's, in the [status](model.md#status) | Its main process has ended. Not final, because a restart makes it run again | The container's files |

A `Finished` workload shows the difference best. All its main containers have ended, and the workload isn't `Terminated`, because it keeps its disks.

### Changing the state

The phase is a column of the record. Each change is an update that also checks the old phase, and of two processes that try at once, only one succeeds.

**Each instance has a record of its own.** A workload has at most one instance that hasn't ended. [The placement states of an instance](scheduling.md#the-placement-states-of-an-instance) has the details of its placement.

On `main`, that record is a row for each instance. It has the request key of the instance, so that a repeated request can find it. Keys belong to a project and to one of two namespaces: `api` for those that a caller sends, and `internal` for those that the server makes up. One key in both gives two instances, and neither namespace can reach the other's. No route creates one yet.

A transaction that touches a workload and its instance updates the workload first. With the same order everywhere, two of them can't block each other.

## Commands

The commands take their names from Docker. Most act on the workload as a whole, and `-c NAME` picks one container:

| Command | Without `-c` | With `-c NAME` |
| --- | --- | --- |
| `stop` | A one-off workload | Not possible |
| `kill` | The whole workload | One main container or sidecar. A plain init container isn't possible |
| `wait` | The default container, or all main containers with `--all` | That container |
| `update` | The lease and the restart policy | Limits for CPU and memory |
| `create`, `run`, `delete`, `prune`, `view`, `list`, `port`, `preview`, `editor` | The workload, or all workloads | Not possible |

[Command execution](command-execution.md#choice-of-the-container) has the others, for programs, output, and files, and [Network ingress](network-ingress.md) has `port` and `preview`.

### Path of a command

Every command goes through the server, including when the worker runs on the same computer.

| Commands | Path from the server | Reason |
| --- | --- | --- |
| `create` | The worker claims a server reservation before boot. The instance waits in the database until the scheduler finds room | See [Workload scheduling](scheduling.md) |
| `stop`, `delete`, `update`, `prune` | The server records the change. For stops, the worker learns what to stop in its report answer and sends the stop through the control socket | The row is enough while the instance waits. The [Workload workflow](workflows/workload/index.md) follows lifecycle changes in the server and finishes pending deletions. How the server delivers a named stop during a database outage remains open in the [effect-first design](../audit/writing.md#effect-first) |
| `exec`, `shell`, `attach`, `logs`, `stats`, `top`, `fs`, `diff`, `wait`, `port`, `debug` | The [proxy-server connection](../../../terms/proxy-server-connection.md) | They only read, or send data back and forth |
| `kill` | The proxy-server connection. It doesn't wait for its [audit record](../audit/writing.md#one-rule-for-each-branch) (proposed) | It works at once and doesn't change the spec |
| Destroying or pausing the virtual machine | The worker, the control socket | It has to work while the proxy hangs, or while the supervisor-server connection is down |
| `view`, `list`, and for a `Finished` workload `wait`, `logs`, and `diff` | The server's own records, and what the host has stored | They work without the virtual machine. [Container processes](container-init.md#operations-on-an-ended-workload) lists what else does |

`run` is a `create` that then follows the instance, and reads the output and the exit status of its main process from the server. [Network ingress](network-ingress.md) has the paths of `preview` and `editor`.

In the API, most of these are `POST /workloads/{id}/VERB`, with the verb of the command: `stop`, `kill`, and `wait`. For `delete`, the verb is `terminate` (proposed), because the record stays. A container has the path `/workloads/{id}/containers/{name}`, with `/top`, `/stats`, `/changes`, and `/files` below it. [Command execution](command-execution.md#routes-and-permissions) has the routes for `attach` and `logs`.

## Create

With `create`, the server records the workload and its first instance. That instance [starts](#start) after a worker claims it.

**What to run** comes from one of these:

| Input | Result |
| --- | --- |
| `-f FILE` | The spec in the file (YAML or JSON) |
| `--image REF`, and a command after `--` | A workload with one container |

Other flags set single fields: `--name`, `--repo` with `--ref`, `--ttl`, `--idle-timeout`, `--restart`, `--cpus`, `--memory`, `--worker-selector`, `--priority`, and `--security`. `--addon NAME` can occur more than once.

| Step | What happens | Who does it |
| --- | --- | --- |
| 1 | Fill in the spec, check it against policy, resolve image tags to digests, and refuse it if [no worker could ever run it](scheduling.md#a-spec-that-fits-nowhere) | Server |
| 2 | Store the workload with its ID, and its first instance as `Waiting` | Server |
| 3 | Choose a worker. That one downloads missing images and claims the instance, which is now `Provisioning`. Its `ttl` starts to count. See [Workload scheduling](scheduling.md) | Server, then worker |
| 4 | Take a virtual machine from the [warm pool](#warm-pool), or boot one. See [Supervision](supervision.md#start) | Worker |
| 5 | Prepare the disks and attach them | Worker, then supervisor |
| 6 | Hydrate the workspace ([the first instance only](../workspaces/volume.md#the-first-instance-only)), and copy the image's home folder to a new home disk. See [Hydration](../workspaces/contents.md#hydration) | Guest agent |
| 7 | Wait for the add-ons to pass their checks | Proxy |
| 8 | Create the containers | Guest agent, when the proxy asks |

The supervisor reports the end of step 8. The instance is still `Provisioning` and uses memory, although nothing of the spec runs yet. The start follows by itself, as a separate call to the guest (proposed).

**`create` prints the ID after step 2,** so it returns at once, even if every worker is busy. `--wait` makes it wait until the main containers run (proposed). `view` and `list` show what a `Waiting` instance waits for.

### Warm pool

Because booting takes time, a worker keeps virtual machines ready before anybody asks (proposed):

- **They're alike in groups.** A group has one set of container images, one CPU architecture, one hypervisor, and one size (proposed). A workload with any other container image boots a machine of its own. For each group, the worker keeps at least one free machine, unless its configuration says otherwise. On macOS there's no pool (proposed), because each disk that arrives after the boot takes over a second.
- **A claim takes one out of the pool,** and the worker boots a replacement at once. Until then, nothing of any workload has run in the machine, so the claim fixes which workload it serves. Workers never return a machine to the pool, because processes, memory, and secrets of the workload could still be in it.
- **After 1 hour, a free machine is too old,** and the worker replaces it. That way, new images get into the pool.
- **Only the first instance of a workload takes one** (proposed). A later one boots a machine of its own, because its disks have to be there at boot.
- **They don't take room on the worker.** The scheduler ignores them, and the worker gives them up when a workload needs their memory. Whether a machine in the pool would help isn't a reason to choose a worker either.
- **If no machine fits,** the worker boots one. That only takes longer.

## Start

Only the server creates an instance. [Starting and stopping](instances.md#starting-and-stopping) says when. A later instance is `Waiting` until a worker has room for it. While only one worker has the newest copy of the disks, [the instance needs that worker](storage.md#stored-copies). A new supervisor boots there on the same folder.

The proxy then runs the reconcile loop, with the order from [Workload model](model.md#containers). For each container, the proxy has the guest agent start it. Once the main containers run, the supervisor reports it and the instance is `Running`.

- **Init containers run after each boot** (proposed), so in each instance. An init container has to work when its own results are already there.
- **Containers keep their files** from one instance to the next, as [What survives](instances.md#what-survives) lists.
- **The system disk is new for each instance** and comes from the current [set of VM images](vm-images.md), so a workload can boot from a newer set next time. A container's root filesystem keeps the digest of its image.

`run` creates a workload and follows its first instance. It returns the exit code of the default container. The codes 125 to 127 stand for a program that couldn't start, or a failure of afakt itself.

Before the main process starts, `run` connects to it (proposed). That way, the program has its input and the size of the terminal from the beginning.

| Flag of `run` | Effect |
| --- | --- |
| `-d` | Prints the ID and returns once the instance has started |
| `-i`, `-t` | Connects the input, or gives the program a terminal. A spec from a file has to set `stdin` or `tty` for that |
| `--rm` | Deletes the workload when the default container ends. With more than one main container, they all end first |

`afakt workload run --image REF -- make test` is the shortest way to run a command. It creates a new workload and streams its output, returning its exit code.

## Launches

A workload's main process can be any program, an agent included. An agent launch is a record of the agents layer. It runs in one instance. For a task or conversation, the server creates an ordinary workload with an [owner](instances.md#owners). [Agent execution](../agents/execution.md#from-the-agent-to-the-result) has the steps, and [What workloads offer to launchers](launchers.md) has the operations that it uses. [Launches that follow each other](../agents/execution.md#launches-that-follow-each-other) compares a new workload with a new instance of the same one.

## `stop` and `kill`

| Command | Effect | Afterwards |
| --- | --- | --- |
| `stop` | `TERM` to the main containers, then to the sidecars in reverse order. `KILL` for what's left after the grace period. Then the virtual machine stops, as after an [exit](#exit) | The workload is `Finished`, and that's final |
| `kill` | A signal to all main processes and sidecars, `KILL` by default. `-s` picks another. The restart policy applies afterwards | Depends on the policy |

- **`stop` frees the memory and keeps the files.** `logs` and `diff` still work. [Container processes](container-init.md#operations-on-an-ended-workload) has the whole list. Services of [add-ons](add-ons.md) such as Docker end too.
- **`stop` refuses while a launcher [uses the workload alone](launchers.md#exclusive-use),** as the agents layer does for each launch. With `--force`, it works, and the launcher finds out how the instance ended.
- **The grace period** is `terminationGrace` from the spec, 10 seconds by default, or `-t`. Neither can be more than 60 seconds (proposed).
- **`kill -s` takes** `INT`, `TERM`, `KILL`, `HUP`, and `WINCH`. With `--exec ID`, the signal goes to a command and not to a container.
- **The API's stop has a `signal`:** `INT`, `TERM`, or `HUP`, and `TERM` without one. A later stop with a shorter `terminationGrace` shortens the first one. Without a terminal, `run` sends a stop with `INT` for a [Ctrl-C](../../../rfcs/0003-workload-commands/signals.md#events), and at a second one the same with `0s`.
- **`KILL` ends the whole container,** commands from `exec` included, because the kernel ends everything in it with its first process.

These actions sound alike, and differ in what's left:

| Action | What's left | Who does it |
| --- | --- | --- |
| Pausing the virtual machine | Everything, but nothing in it runs, the guest agent included | Only [quarantine](containment.md) |
| `stop` | All disks of the workload | A person, for a one-off workload |
| Suspending an instance | Its memory and disks on the worker | afakt, for an [idle conversation](instances.md#idle-conversations) |

The commands go through the guest, and a hostile guest can ignore them. For `stop`, as for `delete`, the supervisor then destroys the virtual machine when its timer runs out.

## Exit

When a main process ends, its container ends. If the restart policy requires it, afakt starts the container again in the same virtual machine. Once the last main container has ended permanently, the instance ends too:

1. The host reads the rest of the output, and stores it with the exit code.
2. Sidecars get `TERM`, in reverse order.
3. The guest sends the [output](input-output.md#when-afakt-collects-it), if the spec enables it, and the changes in the workspace: a [patch](../workspaces/volume.md#the-patch), or without a repository [the archive of its files](../workspaces/contents.md#the-archive-of-the-files) (proposed). The supervisor writes them to the host, and nothing there reads what's in them. People can look at them later without a machine.
4. The guest ends its remaining processes, saves its disks, and answers. [VM init](vm-init.md#shutdown) has the order.
5. The supervisor destroys the virtual machine, writes down how the instance ended, and exits.
6. The instance is `Succeeded` or `Failed`. Its disks stay on the host, and the worker [stores a copy](storage.md#stored-copies).
7. A `delete`, or [their time](storage.md#deletion-by-age), removes the disks. With `run --rm`, that happens at once.

- **The guest's part of step 3 has at most 1 minute** (proposed), and the host has its own limit for the sizes. After a `stop`, it has only what's left of the stop, because [a stop ends the workload](../../../../../../requirements/command-line-tool/workload-commands/stop-workload.yaml) at most 10 seconds after its grace period. Step 4 comes out of the same time. The supervisor keeps some of it back for that step (proposed). A patch or archive that doesn't arrive counts as missing, and the record says so. The files themselves are still on the disks. The worker keeps the output disk until the server has [confirmed the output](input-output.md#when-afakt-collects-it).
- **The host decides about the end,** because it has the restart policy. A guest that never reports the end of its command runs until its lease is over.
- **A guest that doesn't save in time** loses its virtual machine all the same. The instance ends then too, and its record says that the save isn't confirmed (proposed). The next boot repairs the file systems from their journals. Files without a completed sync can be missing.
- **A workload without a command** has nothing that could end. Its instance ends by a `stop`, or after a time without use.

**The exit code** of the whole workload is the one of the default container. `run` returns it, and `wait` prints it.

`activeDeadline` counts from the worker's claim of the instance, so waiting doesn't use it up (proposed), and neither does time in which the instance is `Suspended`. After that time, the supervisor stops the instance, even without a connection to the worker or the server, and it's `Failed`.

### Wait

`wait` blocks until something has happened:

| Option | Waits until |
| --- | --- |
| `--for finished`, the default | The default container has ended. `-c NAME` picks another, and `--all` waits for all main containers. It then prints the exit code, with one line for each container |
| `--for ready` | The condition `ContainersReady` is true (proposed) |
| `--for terminated` | The workload is `Terminated` |
| `--timeout TIME` | The time is over, at the latest |

In a workload without a command, `--for finished` waits for a `stop` or the end of the lease.

## Disconnects

A terminal closes, a laptop with only `afakt` on it goes to sleep, or somebody kills `afakt`. What happens next depends on the command:

| Command | After a disconnect |
| --- | --- |
| `run` | After 30 seconds, the instance ends, as with `stop`. The stop begins with `TERM`, or with `HUP` with `-t`. The workload is then `Finished` and keeps its files |
| `run --rm` | afakt also deletes the workload |
| `run` after the detach keys | The workload goes on |
| `run -d` | The workload goes on (proposed) |
| `exec` | The command goes on. `attach --exec` connects to it again |
| `shell` | Like `exec` |
| `attach`, `logs` | Only the viewer goes away |

The reason for the difference is what people expect. `run` stands for one command in the foreground, and closing the terminal means that nobody waits for it anymore. `exec` starts work in a workload that exists anyway.

- **The detach keys** are `ctrl-p ctrl-q`, and `--detach-keys` changes them. `run` has them only with `-i` and `-t`. With `-i` alone, they're input.
- **The server notices the disconnect** because it holds the client's stream. It records the stop for the worker, which passes it to the supervisor.
- **Sleep of the computer that runs the workload isn't a disconnect.** After it wakes, `run` goes on. The server counts the client's 30 seconds only while it has a connection to the worker, because `afakt` and the workload may be on the same laptop.
- **A lost connection between the host's own processes isn't a disconnect.** When a worker restarts, `run` goes on. When the server restarts, `afakt` has 30 seconds to connect again before that counts as a disconnect.

## Lease

A lease limits an instance, and [not the workload](instances.md#starting-and-stopping). When the first of these runs out, afakt ends the instance:

| Limit | Counts | Change it with |
| --- | --- | --- |
| `ttl`, the time to live | From the worker's claim of the instance. Time in which it's `Suspended` doesn't count | `update --ttl` |
| `idleTimeout` | From the end of the last turn, or of the last `exec` or `shell` if that was later | `update --idle-timeout` |

- **A conversation's workload has no `idleTimeout` in its lease.** The [conversation's own one](instances.md#idle-conversations) suspends the instance in place of ending it. If the `ttl` and that timer run out together, the instance ends, because the lease is a limit.
- **In use** means that a command from `exec` or `shell` or a turn runs, or that somebody has the editor open (proposed). A running main process counts too, except for the harness of a [conversation between turns](instances.md#idle-conversations). A container with `hold` doesn't count, and neither does a `Suspended` instance. An app that waits for requests is in use, which leaves the `ttl` to end it.
- **The supervisor enforces both limits.** It keeps them on disk and enforces them while the worker is down. The [Workload workflow](workflows/workload/index.md) also follows the lease in the server. A finished workload keeps its disks until deletion or the end of its retention time.
- **A `Waiting` instance doesn't use up its lease,** and each new instance gets its own.
- **In the code, the lease has no states of its own.** Users and launchers only see the phases.
- **A worker that has lost its instance without noticing it can't write for it.** At the server, [the instance number](instances.md#counters) is the fence. At the supervisor, it's the worker's run, a number that goes up each time the worker program starts. A supervisor accepts a new worker program only with a higher run of the same worker, and it keeps the highest run that it has seen on disk.

## Termination

Use `delete` to terminate a workload. It also stops a running instance, along with everything in it. In order:

1. The server sets the workload to `Terminating`. From here on, new instances and commands can't get in.
2. The report answer includes the stop. The worker passes it to the supervisor, which sets a timer. Then it sends the guest a request to shut down.
3. The instance ends as after an [exit](#exit): the processes in the guest end, and the guest saves its disks. After the save, the guest answers. **The answer means that the files are safe.**
4. When the answer or the timer comes, the supervisor destroys the virtual machine.
5. The worker deletes the disks, once the server has what [stays after the workload](instances.md#what-survives).
6. The server records the workload as `Terminated`.

A workload without an instance has no virtual machine, so steps 2 to 4 don't apply to it. One whose first instance is still `Waiting` has no disks either, so it's `Terminated` at once.

| Limit | Value |
| --- | --- |
| Grace period for the containers | `terminationGrace` |
| Between `TERM` and `KILL` for the guest's own processes | 1 second (proposed) |
| The supervisor's timer | The grace period and 10 seconds (proposed) |
| For a guest that doesn't answer after a `delete` | 5 seconds (proposed) |

**After a `delete`, the grace period doesn't apply to a guest that doesn't answer.** After the request to shut down, the supervisor also calls [`health`](vm-control-api.md#clock-and-health). If no answer comes within 5 seconds, it destroys the virtual machine at once (proposed). An error counts as an answer. That way, a `delete` of a stuck workload takes less than 15 seconds. The normal timer applies when a limit of the lease runs out, because nobody waits for that end. On a busy computer, an honest guest can take longer than 5 seconds to answer, and would lose its save.

**`delete` waits until the server has confirmed the output.** If 15 seconds pass first, the command says so and returns. The server finishes the delete in the background, which can take until the worker is back. [`delete --force`](scheduling.md#commands-for-workers) doesn't wait for a silent worker, and you lose the output.

**A `delete` takes the workspace with it,** and asks first in a terminal. [Deletion](../workspaces/volume.md#deletion) has `--force`, which skips the question, and `--snapshot`, which keeps a copy.

**When a limit runs out, the supervisor ends the instance itself** and tells the server. The workload keeps its disks.

- Without a worker, the supervisor still ends the virtual machine. The next worker continues with the disks.

**The record stays.** It's how afakt answers what ran, with which image, and how it ended. `view` shows a `Terminated` workload, and `list -a` includes it.

**`prune` terminates workloads at once:** all workloads of the caller in the current project whose main processes ended by themselves. A workload that somebody stopped stays (proposed). It asks first, unless there's `--yes`. `--filter` narrows the choice, and can occur more than once:

| Filter | Workloads |
| --- | --- |
| `until=TIME` | Those that are older |
| `label=KEY=VALUE` | Those with the label |
| `phase=Running` | Also those with a `Running` instance, such as a forgotten one for `shell`, except for those that a launcher [uses alone](launchers.md#exclusive-use). No other filter adds workloads |

Their files go, as after a `delete`.

## View, list, and update

| Command | Shows or changes |
| --- | --- |
| `view` | The spec, the phase and its reason, the conditions, the lease, each container with its status and its effective [security level](security-presets.md), and the add-ons with their versions. `--execs` adds the running commands, and `--json` prints the record |
| `list` | One line for each workload that nobody has deleted, whatever its phase: ID, name, phase, image, count of running containers, age, and what's left of the lease. `-a` adds the `Terminated` ones, `-q` prints only IDs, and `--filter` takes the same filters as `prune` |
| `update` | `--ttl` and `--idle-timeout`, `--restart` for the restart policy, and `-c NAME` with `--cpus` and `--memory` for the limits of a container |

`update` has no flags for other fields. [Effect of a change](instances.md#effect-of-a-change) says what a change of each field does.

## Lost

An instance is `Lost` when afakt can't tell anymore what's in the virtual machine, or the machine is gone. [Supervision](supervision.md) has the details.

| Cause | How afakt notices |
| --- | --- |
| The supervisor ended without writing down how | Its lock on the workload's folder is free, and the [record of the end](supervision.md#adoption) is missing. This only counts once the containers exist. Before that, no command has run, and the worker prepares the workload again |
| The connection to the guest broke | The guest hasn't come back for 30 seconds |
| The guest rebooted (proposed) | It returns with another boot ID |
| The proxy ended, before the step for a [second session](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps) | The supervisor sees it, and destroys the virtual machine |
| The proxy ended, from that step on | A new proxy starts, and the guest doesn't come back to it within [30 seconds](../../../rfcs/0019-workload-trust-boundary/processes.md#a-broken-guest-proxy-connection) |
| The hypervisor process ended | The supervisor sees it |
| The host failed | Its worker finds the free lock after a restart. If the host doesn't come back, somebody [removes the worker with its workloads](scheduling.md#commands-for-workers) (proposed) |
| A quarantine ended with a destroy | The supervisor did it |

- **`Lost` is final for an instance, and not for its workload.** [Crashes](instances.md#crashes) says what comes next. After a quarantine that ends with a destroy, or the removal of a host, the workload is `Blocked`.
- **A proxy that ends during a quarantine** leaves the machine paused, so that end doesn't make the instance `Lost`.
- **A silent worker alone doesn't make an instance `Lost`.** It may still be working, and shows as unreachable. Only a person can end it, with [`delete --force`](scheduling.md#commands-for-workers) (proposed).
- **If a removed host comes back,** the server tells its worker so. The worker destroys the virtual machines that still run there, but keeps their disks. It needs a new token to [join again](../../../rfcs/0023-spiffe-identities/joining.md#after-a-join).
- **[Deletion by age](storage.md#deletion-by-age)** says how long the disks and the output stay.

## Compared with Docker

The commands work as in Docker, except for this. `kubectl` is further away: it has no `start`, `stop`, `pause`, or `kill`, and `rollout restart` creates new pods.

| Command | What's different in afakt |
| --- | --- |
| `create` | It also starts the workload (proposed), and can take a spec with more than one container |
| `run` | A lost connection stops the program after 30 seconds. In Docker, it goes on |
| `start` | There's none. Only the server creates instances |
| `stop` | It has an order: main containers first, then sidecars. The virtual machine stops too, and it's final |
| `kill` | `--exec` sends a signal to one command |
| `pause` | There's none for people |
| `wait` | Docker's command only waits for the end. `--for` can pick something else, such as `ready` |
| `delete`, `prune` | Docker has `rm`. In afakt, the record stays |
| `view`, `list` | Docker has `inspect` and `ps`. `list` has a line for each workload, and not for each container |
| `update` | It also changes the lease |

## Tests that have to pass

- `run --rm` streams the command's output and returns its exit code. The server deletes the workload after the command ends, even if the client stopped waiting.
- `list`, `logs`, `exec`, `stop`, and `delete` work with one container and with two, including when the server and worker share a computer.
- When the command of a workload ends, afakt destroys its virtual machine within the time of a save, and `logs`, `diff`, and `wait` still work.
- In the next instance of a workload, the ID, the files, and Docker's images are the same. The boot ID isn't.
- A worker that restarts finds an ended instance as ended, and not as `Lost`.
- `create` prints the ID while every worker is busy. The instance is `Waiting`, and its `ttl` hasn't begun.
- A workload never gets a second instance while one hasn't ended.
- A launch of another agent never gets the workload, even after its instance has ended. The agents layer checks that from its own records, as [new workload for another agent](../../../../../../requirements/server/other-agent-new-workload.yaml) requires.
- A guest refuses a disk with an older `disksVersion`, and the server refuses a write with a lower instance number.

## In the first iteration

On `main`, [local workloads](../../../../manual/explanation/workloads/index.md) have a shorter life:

- **The commands are** `create`, `run`, `exec`, `shell`, `list`, `view`, and `delete`. `stop` and `logs` wait for the new guest-proxy connection.
- **`create` also starts the container.** Without a command, `catatonit -P` keeps it open. When the main process of `create` or `run` exits with a status, the supervisor records it and asks the guest to save its disks before it stops the virtual machine. The workload is `exited` and keeps its files and status unless `run --rm` deletes it. New `exec` and `shell` calls refuse it from the exit record.
- **`delete` kills the virtual machine** without a shutdown, and deletes its folder. A record doesn't stay.
- **The lease has no limits.** A held workload can run until a `delete` or a restart of the computer.
- **Suspending and launches** come later.
- **A local workload is** `running`, `exited`, `lost`, or `unknown`. The server has a table for its own workloads and can show one by ID, but it can't create one yet. For an instance, it takes a stop from the owner, and a claim, the outcome, and the end from a worker. No worker sends a claim yet. A claim moves a workload to `provisioning`, and the server doesn't move it on at the end of the instance yet. A [removal of a worker](../../../../manual/reference/commands/afakt/afakt-worker-remove.1.md) with `--force` marks its workloads as `lost`, with the reason `unconfirmed`.

## Open questions

- **Does an open editor count as use?** Recommendation: yes, as [Lease](#lease) proposes, because the idle timeout then doesn't end work that somebody has open.
- **Does `kill` need a Temporal workflow?** Recommendation: no. It should work at once. Ending or pausing the virtual machine always goes through the worker.
- **Which labels can a filter find?** `prune` and `list` filter by label, but the spec has no field for labels yet. Recommendation: add `labels` to the spec together with the filter.
- **What does the server call the end of a workload in its API?** Recommendation: `terminate`, like the phases. The command stays `delete`, as people know it from Docker and Kubernetes.
