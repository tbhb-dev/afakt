---
type: Architecture
title: Container processes
description: The processes in a container. Covers process 1, the launcher that applies Landlock, commands from exec, signals, output, exit codes, how they end, and what an ended workload still offers.
x-afakt-id: 01mag7azstfpp8ytb3ckkgzjt7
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
sidebar: {order: 13}
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/missing-program.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/run-command/run-image-command.yaml
    - ../../../../../../constraints/landlock-versions.yaml
    - ../../../../../../constraints/linux-first-process.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Container processes

A container runs one program, and it ends with that program. This page covers that program and the others that run beside it, including process 1, how a command from `exec` enters, and what happens to signals, output, and shutdown.

**afakt doesn't keep a program of its own in a container, with one exception.** The command of a workload is process 1 of its container, as in Docker. Only a command with a terminal has the launcher [as its parent](#with-a-terminal). When it ends, the container ends, and the virtual machine stops with the last main container. The files stay. An agent run works the same way: the program that runs the agent is the command, and the workload ends when that program finishes.

A process with its log is a **task**. That includes a main process, a command from `exec`, and a debug container. [Workload model](model.md) defines the other terms.

![In the guest, the guest agent uses containerd's Go client. containerd's shim starts process 1 of a container: the launcher, which becomes the workload's command. In a container without a command, catatonit is process 1 instead. For exec, the shim starts the launcher beside process 1, and it becomes the command. The output of all these goes through the shim to the guest agent, which writes the logs to the system disk and sends them to the host.](./container-init.d2)

## Division of work

| Program | Where it runs | What it does |
| --- | --- | --- |
| `afakt-guest-agent` | In the guest, as an s6 service | Takes calls from the host. Creates, starts, and ends containers and commands. Writes their logs, and sends the output to the host |
| `containerd`, with a shim for each container | In the guest, as an s6 service | Starts the processes with `runc`. Manages their input and output, and keeps their exit codes |
| The launcher, `afakt-launch` (proposed) | In the container, for a moment. With a terminal, as process 1 | Applies [Landlock](container-hardening.md#landlock), and then becomes the command. With a terminal, it stays as the command's parent |
| [`catatonit`](https://github.com/openSUSE/catatonit) | In a container without a command, as process 1 | Holds the container open. Does nothing else |

**The guest agent uses the [Go client](https://github.com/containerd/containerd/tree/fcd43222d6b07379a4be9786bda52438f0dd16a1/client) for containerd.** It never calls a command-line tool. It never runs `runc` itself. A command from `exec` or `shell` goes through `Exec` of that client.

**The host makes the decisions.** The restart policy, the start order, and the probes belong to the [reconcile loop](supervision.md). When a main process ends, the guest agent reports that and waits. It doesn't restart anything by itself, and it doesn't stop the virtual machine.

[VM init](vm-init.md) describes the services of the guest, and [VM control API](vm-control-api.md) the calls between host and guest.

### afakt's files in a container

The launcher and `catatonit` are static programs that don't need any file from the image. Any Linux image works with them. That includes Ubuntu, Alpine, and an image that contains one static program.

- **They come with the host's afakt,** like the guest agent. The host adds all three to the boot files of each boot, because the [VM image](vm-images.md) has a version of its own.
- **Each container has them in `/.afakt/bin`.** The guest mounts `/.afakt` as a whole and read-only. That matters: in a test with only `/.afakt/bin` mounted, root in the container moved `/.afakt` away and put a launcher of its own there. The next command ran it. With the whole folder as the mount, the move fails with `device or resource busy`.
- **The launcher starts with the command's user and rights,** and not with more. If somebody replaced it after all, they would gain nothing.

## Process 1

| Container | Process 1 | When it ends |
| --- | --- | --- |
| With a command, from the spec or the image | The command. The launcher becomes it with `execve` | The container ends |
| With a command and a terminal | The launcher, with the command as its child | It ends with the command, and the container ends |
| Main container of an `agent` workload | The program that runs the agent, from the launch | The container ends, and with it the launch |
| With `hold`, as in an `empty` workload | `catatonit -P` | It doesn't end by itself. A `stop` ends it |
| `debug-ID` | The shell of the toolbox. See [Debug containers](command-execution.md#debug-containers) | The container ends |

**One agent run is one run of the command.** Agents that work one after another use more than one workload, or more than one start of one workload. Each start boots a new virtual machine on the same files. [Workload lifecycle](lifecycle.md#launches) compares the two.

**`catatonit -P` only waits,** and collects processes whose parent has ended. It's one file of C with about 600 lines, and 67 KB as a static program. It runs as the run user and without capabilities (proposed). In the terms of [development containers](https://containers.dev/implementors/json_reference/), a held container is `overrideCommand: true` with `init: true`. A container without `hold` is `overrideCommand: false`. [Security presets](security-presets.md#development-containers) has more on them.

**A command as process 1 has to behave like one.** Linux treats the [first process of a container](https://man7.org/linux/man-pages/man7/pid_namespaces.7.html) in a special way, and afakt doesn't hide that:

- **It only gets signals that it handles.** A program without a handler for `TERM` doesn't end by it, and gets `KILL` after the grace period. That's the same in Docker without `--init`.
- **It has to collect orphans.** When a process ends before its children, they become children of process 1. If it never waits for them, they stay as zombies until the container ends.

For an image whose program does neither, the command can start an init of its own, such as `tini -- PROGRAM`. The spec has no field for that.

### With a terminal

**The launcher stays as process 1 of a container with a terminal,** and has the command as its child. When `container.create` sets `tty`, the guest agent puts `terminal` into both the container's specification and the launcher's request, and applies `tty_size` from `container.start` before starting process 1 (failing the start if resizing fails). The host leaves `tty` off. As process 1, the command itself would have trouble with these keys:

- **Ctrl+C** sends `INT`. Linux drops it for a process 1 without a handler, so a `sleep` would ignore it.
- **Ctrl+Z** stops a program. Linux drops the stop too if process 1 doesn't handle it. Some programs leave raw mode, stop themselves, and wait for `CONT`. In a container, nobody would send that, and the keys would no longer work.

The launcher does this for the command:

- **It continues the command when it stops,** because no shell is there to do so. The command's process group gets the terminal back first, and then `CONT`. Jobs in an interactive shell work as usual, because the shell is their parent.
- **It passes on `HUP`, `INT`, `TERM`, and `WINCH`** to the command's process group. When a terminal closes, the kernel sends `HUP` only to the launcher. A signal that arrives before the program runs waits for it.
- **It takes the command along when it gets a `KILL`,** which it can't pass on. The kernel then ends the command, also when the launcher isn't process 1. A program that changes its user would lose this. In a container, none can do that, because of `no_new_privs` and the empty set of capabilities.
- **It closes the files that it inherited,** apart from input, output, and error output. Without Landlock, the command could read them through `/proc`.
- **It collects orphans.**
- **It ends when the command ends,** with the same exit code, or 128 plus the number of the signal. It doesn't wait for other processes.

The launcher has the user of the command, and no capabilities that the command doesn't have. The Landlock rules apply to the command alone, and they keep it from sending signals to the launcher. `catatonit` can't take this part, because it only notices children that ended, and not one that stopped.

## The launcher

The launcher is small, and stays so.

Every main process and every command starts through it, also those without Landlock (proposed). A missing program then has the same exit code everywhere, and there's one way into the working folder.

`runc` does the first part, before the launcher runs. It enters the container's namespaces and its cgroup. Then it sets the user and its groups, the capabilities, `no_new_privs`, and the system call filter. The supplementary groups come from `/etc/group` in the image, where the guest agent looks them up. After that, the launcher takes these steps:

1. **Mark all open files but input, output, and error output,** so that none of them gets to the command.
2. **Open the folders that the command may write to,** without following links. In a test, root in a container replaced `/var/tmp` by a link to `/etc`, and a launcher that followed it opened `/etc` to the next command. If one of the work folders is a link, the launcher gives up. [Container hardening](container-hardening.md#files) has the rule for links at the top, such as `/bin`.
3. **Apply the Landlock rules,** if the settings have any. It doesn't need privileges for that, because `no_new_privs` is on by then.
4. **Change to the working folder.** This happens with the user and the limits of the command. For `runc`, the guest agent always names `/`, so a path from a request never gets there.
5. **Become the program,** with `execve`. No process of afakt is left, so signals and the exit code belong to the command.

For a command with a terminal, the launcher closes the files of the first step, and starts itself again. That child takes all the steps, with a process group of its own in the foreground of the terminal. The first launcher [stays as its parent](#with-a-terminal).

The launcher gets its request as an argument (proposed), containing the Landlock rules plus the working folder and the command. The guest agent checks the version of Landlock itself, before it starts anything. Below version 6, the start fails with `landlock_unavailable`. afakt's own kernel has version 10 or later, which supports these limits. Only the kernel for GPUs on Windows is between the two, and [Container hardening](container-hardening.md#kernel-versions) lists what's missing there.

| Exit code | Meaning |
| --- | --- |
| 125 | The launcher couldn't apply the settings (such as because of a link), or the request has `terminal` and the input isn't one. The reason is on the error output |
| 126 | The program exists, but can't run |
| 127 | The program or the working folder doesn't exist |

## A container's life

The guest agent creates containers once the workspace is complete, because they mount it. Each step is a call from the host:

| Call | What the guest agent does |
| --- | --- |
| `container.create` | Prepares the root filesystem and the mounts, and records the settings. Starts nothing |
| `container.start` | Starts process 1: the command, or `catatonit` with `hold` |
| `container.exited`, from the guest | Reports the end of process 1: its exit code, and whether memory ran out |
| `container.stop` | Ends all tasks of the container |
| `container.pause`, `container.unpause` | Freezes the container's cgroup, and thaws it |
| `container.remove` | Deletes the container and its writable layer. It fails while the container runs |

**A container's mounts are final once it exists,** and the workspace is one of them. Nor does the guest pull an image, because the host attached a disk for each one at boot.

**The host sends settings, and no preset name.** In `container.create`, it has already worked out the capabilities, the mounts, and the limits. The guest agent applies them, and its answer says what it applied. By comparing the two, the host catches its own mistakes. A hostile guest can lie in that answer.

**Only the image's files are up to the guest.** It looks up names of users and groups there, and the home folder. The host resolves everything else, including the image's `Entrypoint` and `Cmd`.

**A repeated `container.create` is harmless.** Duplicate requests receive the first answer. Different requests under a name in use fail with `container_exists`. The first `container.create` after a boot has an exception (proposed). If the container exists from the earlier boot, afakt keeps its writable layer and replaces its settings. Each launch in a workload gets its own command that way.

**A create takes 10 minutes at most,** or up to an hour if the request says so. Most of it goes to the first copy of a big image home. [Container filesystem](container-filesystem.md) describes that copy.

### Settings of a container

| Setting | Value |
| --- | --- |
| Process IDs | A namespace of its own. The container sees its own processes only |
| Network, hostname, shared memory between processes | Shared by all containers of the workload |
| cgroups | A namespace of its own, with `/sys/fs/cgroup` read-only. All tasks of a container are in one cgroup |
| Capabilities, system call filter, masked paths | From the container's [security preset](security-presets.md) |
| Mounts | See [Container filesystem](container-filesystem.md) |
| `HOME` | Always set, also for `catatonit`. Without it, `runc` reads the image's `/etc/passwd`, and a large one costs much memory and time. [Versions](#versions) has the details |

The settings start from the [defaults of containerd](https://github.com/containerd/containerd/blob/fcd43222d6b07379a4be9786bda52438f0dd16a1/pkg/oci/spec.go), and none of them gets looser for afakt's own sake. Nothing in the container has to write to the cgroup file system. In a test where an afakt program needed that, root without Landlock could leave its cgroup and lift its own memory limit. It could also end the processes of another command.

### Restart, stop, and end

**A restart by the policy starts the container again** in the same virtual machine. The root filesystem is the same, so files in `/tmp` are still there. `/run` and `/dev/shm` start empty, and commands from `exec` that ran in the container have ended.

**When the last main container has ended permanently,** the host stops the virtual machine. [Workload lifecycle](lifecycle.md#exit) has the steps, and what's saved before.

**`container.stop` ends the tasks in this order:**

1. `TERM` goes to the commands from `exec`, and to the main process.
2. When the main process ends, the kernel ends everything else in the container.
3. In a held container, only the commands get `TERM` at first, because `catatonit` ends at once and takes them with it. When the first process of the last command has ended, `catatonit` gets its `TERM`. Without a running command, that happens right away, stopping the container at once.
4. After the grace period, process 1 gets `KILL`. Every process in the container ends then.

## Commands from exec

For each `exec` or `shell`, the guest agent checks that the container runs and creates the log. It then calls `Exec` on the containerd client with the ID of the command. Shims have `runc` start the launcher beside process 1. Commands share the main process's namespaces, mounts, and memory limits. Their user and Landlock rules differ, as [Security presets](security-presets.md#of-each-task) describes.

| Task | User | Working folder |
| --- | --- | --- |
| Main process | The container's `user`. Root is possible | `working_dir`, then the image's. `/workspace` if that's missing or `/` |
| Launch | The run user, or root if the agent's profile allows it | From the request, else `/workspace` |
| Command from `exec` or `shell` | The run user, never root | From `-w`, else `/workspace`. In a container without that folder, the same as for a main process (proposed) |
| A [hook](security-presets.md#development-containers) of a development container (proposed) | The image's user for tools. In `strict`, the run user | The same as for a command |

The run user has the user and group ID 1000.

**afakt doesn't run steps of its own through `exec`.** The guest agent works on the disks from outside the container, such as when it collects `/output`. Because of that, a call for a command has no field for root, and none that turns Landlock off (proposed).

**Starting a command takes time.** In a test on a Mac, the first byte of output came after 44 and 62 ms (median, two boots). With eight commands at once, it took 59 and 64 ms. The test had one more small program in the path than this design. An agent starts its own tools as children, so it doesn't pay this price. Nobody has measured it on Linux or Windows yet.

### Environment

A task never gets variables from another process. The guest agent puts them together for each one. A later source replaces values from an earlier one:

| Order | Source | Contents |
| --- | --- | --- |
| 1 | The image | Its `Env` |
| 2 | afakt | `HOME` and `USER` from the task's entry in the image's `/etc/passwd`, `TERM`, `LANG`, `XDG_RUNTIME_DIR` (proposed), `AFAKT_SERVER`, the [variables for certificates](container-images.md#certificates), and the [folders of a launch](container-filesystem.md#input-context-and-output): `AFAKT_INPUT_DIR`, `AFAKT_CONTEXT_DIR`, and `AFAKT_OUTPUT_DIR` |
| 3 | The container's `env` | From the spec, for all tasks |
| 4 | The request | The command's own variables. For a launch, also the settings for the LLM gateway |

**afakt keeps the image's `PATH`** (proposed). It adds its own folder at the end, `/.afakt/bin`. For a launch, it also adds the folder of the [harness](container-images.md#images-with-agents), which is part of the image. Some images keep Go or Node.js in a folder of their own, and a fixed `PATH` would hide those.

`AFAKT_SERVER` is the address of the server's API, for `af`, the command for agents. The API [refuses requests from a workload](network-egress.md#internal-names) for now.

A command from `exec` doesn't get the gateway settings of a launch.

## Output and exit codes

The shim keeps open the ends of a task's pipes, or its terminal. It copies the output into named pipes, and the guest agent reads those. The guest agent writes each piece to the task's log on the system disk before it sends it to the host. A client that lost its connection can come back later and continue at the same position.

- **The log belongs to one task.** The guest agent creates it with `O_EXCL`, and next to it stores a hash of the request. The same request a second time finds the existing task, while a different request with the same ID fails.
- **No container can see the logs.** They're in the guest's own `/var/lib/afakt/tasks` (proposed), and no container mounts that folder.
- **The pipes keep the output while the guest agent is down.** They fill up, and the task waits at its next write. The new guest agent asks containerd for the tasks and reads on. Only what the old one had read and not yet written is missing. In the first version, the workload [ends after such a crash](vm-init.md#guest-agent-crashes) all the same.
- **The input remains open meanwhile,** because the shim keeps it open. The end of the input is a call to containerd, and never a side effect of a crash.

**The exit code comes last.** For a main process, all other processes in the container have ended by then, so the log is complete. A command from `exec` can leave children behind with its output pipes still open. After its first process has ended, the guest agent reads what's left for up to 1 second, and then writes the exit code (proposed). Nobody reads what such children print later.

**A signal counts as 128 plus its number,** which is all that containerd reports. [Limits of this design](#limits-of-this-design) says what follows from that.

[Command execution](command-execution.md) describes the format, the size limits, and how long a log stays.

## Signals

| Signal | Who gets it |
| --- | --- |
| `INT` | The process group of the task: its first process and what that started |
| `TERM` and `HUP` for a main process | Its first process only. Ending its children is up to that program |
| `TERM`, `HUP`, and `KILL` for a command from `exec` | The process group of the command |
| `WINCH` | The first process of the task |
| `KILL` for a main process | The whole container, commands from `exec` included, because the kernel [ends all processes](https://man7.org/linux/man-pages/man7/pid_namespaces.7.html) with process 1 |
| `TERM`, when the container stops or the workload ends | The main process, and the first process of each command. `catatonit` gets it after the commands have ended. After the grace period, everything in the container gets `KILL`. [VM init](vm-init.md#shutdown) has the whole order for the end of a workload |

`runc` makes each task the leader of a session and a process group of its own. The programs that it starts join that group, with two special cases:

- **`setsid` leaves the group.** Signals for the task don't go to such a program. Nor do they go to a job of an interactive shell, which has a process group of its own.
- **`&` in a script stays in the group.** The shell makes the program ignore `INT`, so only the other signals end it.

**The guest agent sends signals itself,** and not through containerd. When a task starts, it opens a [handle of the kernel](https://man7.org/linux/man-pages/man2/pidfd_open.2.html) for the first process, so a later process with the same number never gets the signal. **Once the first process has ended, the guest agent doesn't send signals anymore,** and the programs left behind go on. If the process ends in the moment of the signal, its children can still get it. A real terminal behaves the same way.

**With a terminal, the group of the task has only the launcher in it.** The command has a group of its own, and gets the signals [from the launcher](#with-a-terminal). A `KILL` ends both. The programs that the command started in the foreground get a `HUP` from the kernel then. If one ignores it, it goes on.

No other process stands between afakt and a program without a terminal. A harness gets the `TERM` itself and can save its work. That's one reason why afakt limits tasks with [Landlock](container-hardening.md#landlock) and not with a wrapper such as Bubblewrap. In a test with that wrapper, the harness got `KILL` and couldn't react.

With a terminal, Ctrl-C arrives as a character. The kernel turns it into a signal for the program in the foreground and its children, as on any Linux system.

## Operations on an ended workload

The virtual machine of an `exited` workload is gone. What the host has stored still works, and everything else needs a `start`:

| What | After the end |
| --- | --- |
| The state, the outcome, and the exit codes, with `view` and `wait` | Yes |
| The logs of main processes, with `logs` | Yes, the host has them |
| The changes in the workspace, with `diff` | Yes, as the guest sent them at the end (proposed) |
| `/output` | Yes, as an archive from the same moment (proposed) |
| `start`, `delete`, and saving the workspace | Yes |
| `exec`, `shell`, `debug`, `attach`, `fs`, `top`, `stats`, `port`, and `diff -c` | No. They fail with `workload-exited` (proposed), and the message names `start` |
| The logs of commands from `exec` | No. The next boot deletes them (proposed) |

**`start` runs the command again,** and that can be the wrong thing for somebody who only wants to look at the files. `start --hold` boots the workload with `catatonit` in place of the command (proposed). `exec`, `shell`, and `fs` work then, and a `stop` ends it.

## Limits of this design

A program of afakt's own as process 1 could do more. These points are the price for not having one. They're all rare, and they become issues when they hurt:

| Case | What happens |
| --- | --- |
| **A command returns 137 itself** | It looks as if `KILL` had ended it. Every code from 129 on looks like a signal too |
| **The program of a command doesn't exist** | The start succeeds, and the exit code is 127. A program that returns 127 looks the same. Only the message on the error output tells them apart |
| **An `exec` leaves processes behind** | They run until the container ends, and count against its memory. They keep the user and the Landlock rules of the command |
| **A command starts a program with `setsid`** | It doesn't get the signals for the command, and not even `KILL`. It runs until the container ends |
| **A command ends, and leaves programs in its group** | Signals for the command have no effect anymore. End such a program with an `exec` of `kill` |
| **The main process ends while an `exec` runs** | The kernel ends the `exec` too, with the code 137 |
| **The command has no handler for `TERM`** | Each stop takes the whole grace period |

## Limits

| What | Limit | What happens then |
| --- | --- | --- |
| Running tasks in a workload | 16, without main processes (proposed) | The next one fails with `too_many_tasks` |
| Size of a request | 64 KiB | The guest agent refuses it |
| Wait for containerd | 15 seconds | The call fails with `containerd_not_ready` |

## When something fails

| What fails | What happens |
| --- | --- |
| **The program doesn't exist, or can't run** | The task ends with 127 or 126. Everything else in the container goes on. If it's the main process, the container ends |
| **`catatonit` ends** | The kernel ends all processes of the container. The proxy starts a container with `hold` again (proposed) |
| **containerd ends** | Running tasks go on, because each container has a shim of its own that holds it. s6 starts containerd again. The guest agent connects to it and looks up its containers and tasks. A new command waits for that |
| **The guest agent ends** | The containers and tasks run on, and wait when their pipes are full. s6 starts the guest agent again after about a second. In the first version, it can't authenticate to the host anymore, and the workload is `lost` after 30 seconds. See [VM init](vm-init.md#guest-agent-crashes) |
| **containerd has no record of a task** | The guest agent adds an exit with the mark `lost` to its log. `afakt workload exec` exits with 125 |
| **A container runs out of memory** | The kernel ends a process in it. If that's the main process, the report says `oom_killed` |

See [VM control API](vm-control-api.md#containers) for the errors of `container.create`.

## Versions

**The guest needs `runc` 1.6.1 or newer.** The project maintains the newest minor release and the two before it, and 1.3, which Alpine 3.22 has, isn't among them anymore ([policy](https://github.com/opencontainers/runc/blob/e1a1ad5b5b6c90e7afa5b43db4f153d7caf4d2f0/RELEASES.md)). Each command from `exec` brings a process with root in the guest into contact with the container for some milliseconds, so fixes there count.

| Known attack | In afakt |
| --- | --- |
| A working folder such as `/proc/self/fd/7` leads out of the container (CVE-2024-21626) | `runc` never gets a folder from a request. In a test, all tries failed |
| Root in the container overwrites `runc` while it enters (CVE-2019-5736) | 695,050 tries against 100 commands failed |
| A large `/etc/passwd` in the image makes `runc` slow (CVE-2026-135844) | `runc` only reads the file when `HOME` is missing. afakt always sets it |

If a program escapes, it ends up in the guest, and the virtual machine is still the boundary.

## Tests that have to pass

- **Any image.** A command, an `exec`, and a held container work with Ubuntu and Alpine, and with an image containing one static program and no shell.
- **The end of the command ends the workload.** The container and the virtual machine are gone, the host has all output and the exit code, and after a `start` the files are there.
- **Leftovers.** A command starts children with `setsid` and with a double fork, and ends. Its exit code arrives within 2 seconds, although the children hold its output. They're gone once the container has ended.
- **A held container that stops.** A command with a handler for `TERM` has the whole grace period. When it ends earlier, or when no command runs, the container stops at once.
- **Commands that start while the container stops.** Each one either fails to start or ends with 137 (in 120 of 120 stops), with no leftover process.
- **1,000 commands in a row.** The number of open files in the guest agent and in the shim doesn't grow.
- **Crashes.** containerd dies while a task writes output. The task goes on, and its input is still open. The client gets each entry once. The same has to work for the guest agent once it can keep its [key](identity.md#open-questions).
- **Attacks from inside.** Root in the container tries to move `/.afakt`, write there, replace a writable folder with a link, leave its cgroup, or trace another command. Each try fails.
- **Capabilities.** The bounding set of a launch, of a command, and of `catatonit` is empty.
- **Repeats.** The same request twice starts one task. A changed request with the same ID fails.

A prototype on a Mac passed the tests with images, capabilities, and attacks, and 30 stops instead of 120. When its guest agent crashed, it lost the output that it had read, because it didn't write a log. The other tests haven't run yet.

## In the first iteration

A workload has one container. `afakt-guest-init`, process 1 of the guest, starts it and each command beside it, with the Go client for containerd. It sends the signals itself. [The path of a command](command-path.md) describes it.

- **Process 1 in the container** is the container's own command already, or the launcher as its parent when `container.create` sets `tty`. In a workload without one, `catatonit` holds the container open.
- **The virtual machine stops** after the main command ends. `exec` and `shell` then refuse the workload.
- **A command** starts through the launcher (as user 1000, without capabilities). Its working folder is the main process's, unless the request specifies one. When it ends, its children in the container stay.
- **Output** goes to a log for each command in the guest's `/run`, with up to 16 MiB that nobody has read yet. It goes away with the command.
- **Up to 64 commands can run at once,** beside the main process. One more fails with `too_many_tasks`.
- **The main process starts through the launcher too.** There's no Landlock yet.
- **containerd is 2.3,** which its project supports until April 2028. The daemon, the shim, and the client have the same version. The daemon has no Kubernetes plugins, and doesn't load the ones that transfer images. It doesn't load its Node Resource Interface either, which can start other programs as root. The boot test on a Mac checks this in the running daemon.

## Open questions

- **How do people look into an ended workload without running its command again?** Recommendation: `start --hold`, as [described](#operations-on-an-ended-workload). The alternative is a copy of its files in a new workload, which takes longer and loses the root filesystem.
- **Do main processes without Landlock start through the launcher too?** Recommendation: yes. It only becomes the program then. Without it, a missing program would be an error of the start in `standard`, and the exit code 127 in `strict`.
- **Is 1 second right for the rest of the output?** Recommendation: start with it. A longer time delays the exit code of each command that leaves something behind.
