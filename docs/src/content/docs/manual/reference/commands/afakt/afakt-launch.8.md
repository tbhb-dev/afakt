---
type: CLI Reference
title: afakt-launch(8)
sidebar:
  label: afakt-launch
  order: 100
description: The program that becomes a container's command.
tags: [afakt, cli]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    surface: cli
    at: "2026-12-23T12:00:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-launch(8)

## Name

afakt-launch - become the command of a container

## Synopsis

```text
afakt-launch REQUEST
```

## Description

A static Linux program that doesn't need any file from a container image. It takes one request and sets up what the command needs. Then it replaces itself with the command by `execve`. The command keeps the process ID, the user, the environment, and the input and output of the launcher, and doesn't get any other open file. With `terminal`, the launcher stays as the parent of the command.

Each container in a VM has the launcher as `/.afakt/bin/afakt-launch`, in a folder that's mounted read-only. The commands from [`exec`](afakt-workload-exec.1.md) and [`shell`](afakt-workload-shell.1.md) start through it, without `landlock`. The main process of a workload doesn't.

`REQUEST` is one JSON object. The request needs `dir` and `command`. `landlock` and `terminal` are optional, and any other member is an error.

`dir`
: The working folder of the command.

`command`
: The program and its arguments, as a list of strings. The launcher looks up a program name without a slash in `PATH`, as a shell does it.

`landlock`
: The [Landlock](https://docs.kernel.org/userspace-api/landlock.html) limits of the command and its children. Without this member, the command has none. It's an object with these members, and any other member is an error. Each folder is an absolute path.

`landlock.rules`
: The file rules, which are `launch` or `wide`. Required.

`landlock.home`
: The home folder, which the command may write to.

`landlock.runtimeDir`
: The folder in `XDG_RUNTIME_DIR`, which the command may write to.

`landlock.readPaths`
: More folders to read and run, such as read-only volumes.

`landlock.writePaths`
: More folders that the command may write to.

`terminal`
: If `true`, the command is a child of the launcher, with a process group of its own in the foreground of the terminal on standard input. The default is `false`. No container uses it yet.

## Terminal

With `terminal`, the launcher does the following until the command ends:

- If the command stops, such as by Ctrl+Z, its process group gets the terminal back and `SIGCONT`.
- Its process group also gets each `SIGHUP`, `SIGINT`, `SIGTERM`, and `SIGWINCH` that the launcher receives. One that arrives before the command runs waits for it.
- If the launcher gets a `SIGKILL`, the kernel ends the command too. That doesn't hold for a command that changes its user, or for other processes.
- Processes whose parent has ended become children of process 1. The launcher collects them there.

Before it starts the command, the launcher closes each file that it inherited, apart from standard input, output, and error. It doesn't wait for other processes when the command ends. The limits from `landlock` apply to the command, and not to the launcher.

## Limits

The launcher needs Landlock ABI 6 or later, and it restricts every kind of access below that the kernel's version knows.

Files
: With `launch`, the command can read and run `/usr`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/etc`, `/opt`, `/proc`, `/input`, `/context`, `/.afakt/bin`, `/.afakt/ca`, `/.afakt/info`, and `/.afakt/addons`. Read-only access covers `/sys/devices/system/cpu` and `/sys/fs/cgroup`. The command can change `/workspace`, `/output`, `/tmp`, `/var/tmp`, `/dev/shm`, and the folders from the request. Of the devices, it can use `/dev/null`, `/dev/zero`, `/dev/full`, `/dev/random`, `/dev/urandom`, `/dev/tty`, `/dev/ptmx`, and its own terminal. It can't list `/` or open a new terminal. With `wide`, it can also read, change, and run everything in each folder at the top, apart from `/.afakt`, `/dev`, `/proc`, and `/sys`, where the `launch` rules apply. A link at the top doesn't get a rule of its own.

Links
: The launcher doesn't follow any link in the paths above. A missing path doesn't get a rule, and neither does `/`, which a user without a home has. A link in a folder to read doesn't get a rule either. A link anywhere in the path of a folder that the command may write to stops the launcher.

Ports
: The command can connect over TCP and send over UDP to these ports: 22, 25, 53, 80, 110, 143, 443, 465, 587, 853, 993, 995, 1433, 1521, 2345, 3000 to 3010, 3306, 4000 to 4010, 5000 to 5010, 5173, 5432, 5678, 6379, 8000 to 8010, 8080 to 8090, 8443, 9000 to 9010, 9042, 9222, 9229, 9418, 11211, 27017, and 60000 to 61023. It can listen on port 0, and over TCP on the ports from that list for debuggers, databases, caches, development, and the range from 60000. UDP needs ABI 10.

Signals and Unix sockets
: Signals and abstract Unix sockets reach only the command and its children. From ABI 9, that includes Unix sockets with a path, also in a folder that the command may write to.

## Exit status

If the command starts, its exit status is the only one. With `terminal`, a command that a signal ended counts as 128 plus the signal's number. Otherwise, the launcher writes one line on standard error and exits with one of these:

`125`
: The launcher failed, such as when the request is invalid or it can't enter the working folder. For a request with `terminal`, standard input isn't the terminal of the launcher's session. With `landlock`, the path of a folder that the command may write to has a link, or the kernel's Landlock is older than ABI 6. The message for the second names `landlock_unavailable`.

`126`
: The program exists, but can't run.

`127`
: The program or the working folder doesn't exist.

## Examples

```console
$ afakt-launch '{"dir":"/tmp","command":["pwd"]}'
/tmp
$ afakt-launch '{"dir":"/","command":["ls","/var/log"],"landlock":{"rules":"launch"}}'
ls: cannot open directory '/var/log': Permission denied
```
