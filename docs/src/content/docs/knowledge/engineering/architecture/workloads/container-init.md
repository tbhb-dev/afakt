---
type: Architecture
title: Container init
description: The first process in each container. Covers how it starts tasks and ends them, its socket, signals, output, and what happens when it fails.
x-afakt-id: 01mag7azstfpp8ytb3ckkgzjt7
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T03:23:40Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T03:23:40Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Container init

Every container in a workload starts with the same program, `afakt-container-init`. It's process 1 in the container. All other processes there come from it. It also passes signals on to them, and cleans up what they leave behind.

A program such as `tini` can do some of that. afakt needs more, because a container of a workload has more than one job in its life. An agent's launches come one after another, and people run commands beside them. Each of these is a **task**: a process with all its children. afakt has to know the output and the exit code of each task, and has to end every process in it. `afakt-container-init` does that from the inside, where the processes are.

[Workload model](model.md) defines the other terms.

![In the guest, s6 runs containerd and afakt-guest-agent as services. The guest agent uses containerd to create, start, and delete containers. In each container, afakt-container-init is process 1. The guest agent dials its socket for each new task or signal. afakt-container-init starts the main process, each launch, and each command in a cgroup of its own. It writes the output of all tasks to log files on the system disk. The guest agent reads the logs and sends them to the host.](./container-init.d2)

## Division of work

| Program | Where it runs | What it does |
| --- | --- | --- |
| `afakt-guest-agent` | In the guest, as an s6 service | Takes calls from the host. Creates, starts, and deletes containers. Sends the output of tasks to the host |
| `containerd` | In the guest, as an s6 service | Creates and deletes containers for the guest agent |
| `afakt-container-init` | In each container, as process 1 | Starts and ends tasks. Writes down their output and exit codes |

**containerd knows containers, and not tasks.** The guest agent uses it through its [Go client](https://github.com/containerd/containerd/tree/fcd43222d6b07379a4be9786bda52438f0dd16a1/client), and not through a command-line tool. It only ever starts process 1 of a container. Commands don't need it, and they go on when containerd restarts.

**The host makes the decisions.** The restart policy, the start order, and the probes belong to the [reconcile loop](supervision.md). When a main process ends, `afakt-container-init` reports that and waits. It doesn't restart anything by itself.

[VM init](vm-init.md) describes the services of the guest, and [VM control API](vm-control-api.md) the calls between host and guest.

### The binary

`afakt-container-init` is a static Go binary without cgo, and it doesn't need a file from the image. Any Linux image works with it. That includes Ubuntu, Alpine, and an image that contains one static program.

Its version always matches the guest agent. The host adds both to the boot files of each workload, because the [VM image](vm-images.md) has a version of its own. In the guest, the binary is in `/run/afakt/bin`, and each container has that folder as `/.afakt/bin`, read-only.

## A container's life

The guest agent creates containers once the workspace is complete, because they mount it. Each step is a call from the host:

| Call | What the guest agent does |
| --- | --- |
| `container.create` | Prepares the root filesystem and the mounts, and records the settings. Starts nothing |
| `container.start` | Starts `afakt-container-init`, or finds it running. Then has it start the main process, unless the container has `hold` |
| `container.exited`, from the guest | Reports the end of the main process: its exit code or signal, and whether memory ran out |
| `container.stop` | Ends all tasks and then `afakt-container-init` |
| `container.pause`, `container.resume` | Freezes the container's cgroup, and thaws it |
| `container.remove` | Deletes the container and its writable layer. It fails while the container runs |

**A container's mounts are final once it exists,** and the workspace is one of them. The guest doesn't pull an image either, because the host attached a disk for each one at boot.

**The host sends settings, and no preset name.** In `container.create`, it has already worked out the capabilities, the mounts, and the limits. The guest agent applies them, and its answer says what it applied. By comparing the two, the host catches its own mistakes. A hostile guest can lie in that answer.

**Only the image's files are up to the guest.** It looks up names of users and groups there, and the home folder. The host resolves everything else, including the image's `Entrypoint` and `Cmd`.

**A repeated `container.create` is harmless.** The same request again gets the first answer. A different request under a name in use fails with `container_exists`.

**A create takes 10 minutes at most,** or up to an hour if the request says so. Most of it goes to the first copy of a big image home. [Container filesystem](container-filesystem.md) describes that copy.

### Settings of a container

| Setting | Value |
| --- | --- |
| Process 1 | `/.afakt/bin/afakt-container-init`, as root. The image's own command only ever runs as its child |
| Process IDs | A namespace of its own. The container sees its own processes only |
| Network, hostname, shared memory between processes | Shared by all containers of the workload |
| cgroups | A namespace of its own, with `/sys/fs/cgroup` writable for root in the container |
| Capabilities, system call filter, masked paths | From the container's [security preset](security-presets.md) |
| Mounts | See [Container filesystem](container-filesystem.md) |

The settings start from the [defaults of containerd](https://github.com/containerd/containerd/blob/fcd43222d6b07379a4be9786bda52438f0dd16a1/pkg/oci/spec.go). **The writable cgroup mount is the one addition for all containers.** `afakt-container-init` needs it to give each task a cgroup. A task that isn't root can't write there.

### Stop, start, and restart

**When the main process ends, the container stays.** `afakt-container-init` is still there, and so are the files. A restart by the policy runs the command again in the same container. Launches share the container too, so one can find files that an earlier one left in `/tmp`. Such leftovers give it no rights that it doesn't have already.

**`stop` ends `afakt-container-init` too** (proposed). It sends `TERM` to every task in the container and waits for the grace period. Then it ends the remaining tasks, and itself last. A later `start` runs a new `afakt-container-init` on the same root filesystem. `/run` and `/dev/shm` are empty then, while other changed files are still there. [Lifecycle](lifecycle.md) lists what each step keeps.

**When the workload terminates,** the guest agent stops each container in the same way. If one is still there after the grace period, it has containerd send `KILL`. It waits for the end of the container and removes it with its writable layer. Only then does the guest [shut down](vm-init.md).

**A container with `hold` has no main process.** `afakt-container-init` waits for launches and commands. This is how an `agent` or `empty` workload works. In the terms of [development containers](https://containers.dev/implementors/json_reference/), that's `overrideCommand: true` with `init: true`. A container without `hold` is `overrideCommand: false`. [Security presets](security-presets.md#development-containers) has more on them.

## The socket

`afakt-container-init` listens on a Unix socket, `/.afakt/ctl/container-init.sock`. Outside, the folder is under `/run/afakt/ctl`, with one subfolder for each container (proposed). They belong to root, with mode 0700. `afakt-container-init` doesn't listen on a network port.

**Only the guest agent may connect.** `afakt-container-init` asks the kernel who the caller is, through [`SO_PEERCRED`](https://man7.org/linux/man-pages/man7/unix.7.html). It accepts user 0 with process ID 0. The kernel reports a process ID of 0 when the caller is outside the container's process namespace, so no process in the container should pass this check, not even root. A test on afakt's kernel still has to confirm that.

**The messages:**

- The first connection has a `hello` with the build. If it differs from the guest agent's, the start fails with `container_init_mismatch`.
- After that, the guest agent opens one connection for each call. It sends one JSON-RPC request, which ends with a newline and has 64 KiB at most. The answer comes as soon as the task has started, or has failed to.
- The parameters are the ones from the host, without the field `tunnel`. The guest agent handles the streams to the host itself.
- If the task takes input, `afakt-container-init` keeps the connection open for it. The host sends input there, as well as new terminal sizes and the end of the input. They're the messages of the [stream](command-execution.md#the-stream), unchanged. It uses channels 0 and 4, and `[255, 0]`. A length of four bytes, big-endian, comes before each one.
- **Output never goes through the socket.** It goes to the task's log.

## Starting a task

For each task, `afakt-container-init` creates a cgroup and starts a process in it. The name is `main-<id>`, `launch-<id>`, or `exec-<id>`. The process then prepares itself, in this order, and becomes the program that it's meant to run:

1. **Start a session** with `setsid`. With a terminal, open a new one, make it the session's terminal, and set its size.
2. **Limit the capabilities.** Remove from the bounding set what the task's settings don't allow, while the process still has the right to.
3. **Change the user** and its groups. The supplementary groups come from `/etc/group` in the image.
4. **Set `no_new_privs`,** if the settings say so. After that, no `setuid` program can raise the task's rights.
5. **Apply the Landlock rules,** if the settings say so. [Container hardening](container-hardening.md) has the rules.
6. **Change to the working folder** and run the program with `execve`.

If a step fails, the task fails before its program runs. No task starts with fewer limits than its settings say.

| Task | User | Working folder |
| --- | --- | --- |
| Main process | The container's `user`. Root is possible | `working_dir`, then the image's, then `/` |
| Launch | The run user, or root if the agent's profile allows it | From the request, else `/workspace` |
| Command from `exec` or `shell` | The run user, never root | From `-w`, else `/workspace`. In a container without that folder, the same as for a main process (proposed) |
| A [hook](security-presets.md#development-containers) of a development container (proposed) | The image's user for tools. In `strict`, the run user | The same as for a command |
| afakt's own steps, such as collecting the output | What the step needs, root included | What the step needs |

The run user has the user and group ID 1000. **The host enforces the rule against root.** In the guest, a person's command and one of afakt's own look the same. Because of that, the server refuses a command as root, and one without Landlock. For a local workload, the workload proxy does.

### Environment

A task inherits nothing from `afakt-container-init`. `afakt-container-init` builds the environment again for each one. A later source replaces values from an earlier one:

| Order | Source | Contents |
| --- | --- | --- |
| 1 | The image | Its `Env` |
| 2 | afakt | `HOME` and `USER` from the task's entry in the image's `/etc/passwd`, `TERM`, `LANG`, `AFAKT_SERVER`, the [variables for certificates](container-images.md), and the [folders of a launch](container-filesystem.md#input-context-and-output): `AFAKT_INPUT_DIR`, `AFAKT_CONTEXT_DIR`, and `AFAKT_OUTPUT_DIR` |
| 3 | The container's `env` | From the spec, for all tasks |
| 4 | The request | The command's own variables. For a launch, also the settings for the LLM gateway |

**afakt keeps the image's `PATH`** (proposed). It adds its own folder at the end, `/.afakt/bin`. For a launch, it also adds the folder of the [harness](container-images.md#images-with-agents), which is part of the image. Some images keep Go or Node.js in a folder of their own, and a fixed `PATH` would hide those.

A command from `exec` doesn't get the gateway settings of a launch.

## Output and exit codes

Each task has a log on the guest's system disk. `afakt-container-init` writes to it, and the guest agent reads it and sends it on. A client that lost its connection can come back later and continue at the same position, even after a crash of the guest agent. `afakt-container-init` doesn't have to be alive for that.

- **The log belongs to one task.** `afakt-container-init` creates it with `O_EXCL`, and next to it stores a hash of the request. The same request a second time finds the existing task, while a different request with the same ID fails.
- **Only root can read the logs.** In the container, their folder is `/.afakt/tasks`, with mode 0700.
- **The exit code comes last.** `afakt-container-init` writes it only when all processes of the task are gone and all output is in the log. After an exit code, a client can stop reading.
- **A signal counts as 128 plus its number.** A process that `KILL` ended has the exit code 137.

[Command execution](command-execution.md) describes the format, the size limits, and how long a log stays.

## Signals

| Signal | Who gets it |
| --- | --- |
| `INT`, `TERM`, `HUP`, and others from the host | The process group of the task's first process |
| `KILL` | All processes in the task's cgroup, through [`cgroup.kill`](https://docs.kernel.org/admin-guide/cgroup-v2.html) |
| `TERM`, when the container stops or the workload ends | Every task: the main process, launches, and commands. After the grace period, everything in the container gets `KILL`. [VM init](vm-init.md) has the whole order for the end of a workload |

No other process stands between `afakt-container-init` and the program. A harness gets the `TERM` itself and can save its work. That's one reason why afakt limits tasks with [Landlock](container-hardening.md#landlock) and not with a wrapper such as Bubblewrap. In a test with that wrapper, the harness got `KILL` and couldn't react.

With a terminal, Ctrl-C arrives as a character, and the kernel turns it into a signal as on any Linux system.

## End of a task

When the first process of a task ends, so does the task. Its children can still run then, and `afakt-container-init` ends them:

1. The first process exits, and `afakt-container-init` collects its exit code.
2. A write to `cgroup.kill` ends all processes in the cgroup.
3. `afakt-container-init` waits until the cgroup is empty, which the kernel reports as `populated 0`.
4. Then it reads the rest of the output, and writes the exit code to the log.

**A process can't avoid this without root.** Neither `setsid` nor a double fork leaves the cgroup. A launch can't leave anything running for the next one.

**afakt collects the output of a launch in a task of its own,** after the harness has ended. The cleanup leaves that task alone.

This has two gaps:

- **A main process that runs as root** can move its processes to another cgroup. For a launch as root, Landlock prevents that.
- **Containers that a task starts through Docker** belong to Docker, and not to the task. They run until the virtual machine ends. In a test, one was still up after afakt had cleaned up the launch that started it. [Add-ons](add-ons.md) has more on that.

**A command that runs beside a launch isn't part of it.** It has a cgroup of its own, so the end of the launch doesn't end it. From then on, its network traffic counts as the workload's.

**`afakt-container-init` collects orphaned processes too.** When a process ends before its children, the kernel gives them to process 1. It waits for each one, so that no zombie remains.

## Limits

| What | Limit | What happens then |
| --- | --- | --- |
| Running tasks in a workload | 16, without main processes (proposed) | The next one fails with `too_many_tasks` |
| Size of a request | 64 KiB | The guest agent refuses it |
| Wait for containerd | 15 seconds | `container.create` fails with `containerd_not_ready` |
| Open files | The number doesn't grow with the tasks of the past | `afakt-container-init` closes its ends of the pipes and the process handle of each task. A prototype that didn't failed after about 700 tasks |

The guest agent counts the tasks, because each container has its own `afakt-container-init`.

## When something fails

| What fails | What happens |
| --- | --- |
| **The program doesn't exist, or can't run** | The task fails, and the answer says why. Everything else in the container goes on |
| **`afakt-container-init` ends** | The kernel [ends all processes of the container](https://man7.org/linux/man-pages/man7/pid_namespaces.7.html). The guest agent adds an exit with the mark `lost` to each log that has none. For a main process, the restart policy decides. A launch ends as `lost` with the reason `container-lost`, and `afakt workload exec` exits with 125. The next start uses the same root filesystem, workspace, and `/output` |
| **containerd ends** | The containers and tasks run on, because each container has a small process of its own that holds it. s6 starts containerd again. The guest agent connects to it and looks up its containers. No stream of a task ends because of this |
| **The guest agent ends** | The containers and tasks run on, and their output goes to the logs. s6 starts the guest agent again after about a second. It finds the containers through containerd and dials each socket again. The host sees a new session with the same boot ID, so the workload isn't `lost` |
| **The socket connection breaks** | The guest agent dials again. A task whose connection for input breaks keeps running |
| **A container runs out of memory** | The kernel ends a process in it. If that's the main process, the report says `oom_killed` |

Errors of `container.create`:

| Error | Cause |
| --- | --- |
| `invalid_params` | A field breaks the format |
| `container_exists` | Another container has this name |
| `unknown_user` | The image has no such user or group |
| `image_not_attached` | The guest has no disk with this image |
| `workspace_not_hydrated` | The workspace isn't complete yet |
| `home_seed_too_large` | The image's home takes more than half of the home disk |
| `scratch_full` | The scratch disk has no space for the writable layer |
| `unknown_addon`, `addon_not_ready` | The VM image doesn't have the add-on, or its check failed |
| `containerd_not_ready` | containerd didn't answer in time |
| `create_failed` | Any other failure |

## Tests that have to pass

- **The check of the caller.** A process in the container connects to the socket. `afakt-container-init` refuses it, whether it runs as the run user or as root. It also refuses a debug container, which shares the process namespace.
- **Any image.** The container starts from Ubuntu, from Alpine, and from an image with one static program and no shell.
- **The end of a task.** One starts children with `setsid` and with a double fork. After its exit code, they're gone, and no output follows.
- **1,000 tasks in a row.** The number of open files in `afakt-container-init` doesn't grow.
- **Crashes.** containerd dies while a task writes output, and then the guest agent does. The task goes on, and the client gets each entry once. When `afakt-container-init` dies, each open log gets its `lost`.
- **Capabilities.** The bounding set of a launch and of a command is empty. The one of `afakt-container-init` isn't.
- **Repeats.** The same request twice starts one task. A changed request with the same ID fails.

## In the first iteration

`afakt-container-init` doesn't exist yet, and a workload has one container. `afakt-guest-init`, process 1 of the guest, runs `ctr` for each step. That's the command-line client of containerd. [Command path](command-path.md) describes it.

- **Process 1 in the container** is the container's own command.
- **A command** runs through `ctr tasks exec`, with the settings of the container. When it ends, its children in the container can stay.
- **Output** goes to a file for each command in the guest's `/run`. It stays until the guest ends.
- **The main process and all other calls share 16 places.** [Issue 632](https://github.com/tbhb-dev/afakt/issues/632) tracks the missing error message.

Networking for workloads comes first, inside `afakt-guest-init`. s6, the guest agent, and `afakt-container-init` follow.
