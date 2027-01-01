---
type: CLI Reference
title: afakt-workload-run(1)
sidebar:
  label: afakt workload run
  order: 6.15
description: Run a command in a new workload and return its exit status.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-24T15:05:21Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-workload-run(1)

## Name

afakt-workload-run - run a command in a new workload

## Synopsis

```text
afakt workload run --local [--disk NAME=SIZE] [--image REF] [--llm-profile NAME] [--allow-private ADDRESS:PORT]... [--rm] [-i [-t]] [-- COMMAND [ARG...]]
```

## Description

Creates a workload with `COMMAND` as its main process, as `create` does. If the image has an `ENTRYPOINT`, `COMMAND` goes behind it, as its arguments. Then it waits for the command to end. The command starts once `run` is ready to pass on what it prints. Standard output stays apart from standard error.

`run` gets the images and [cleans the cache](afakt-workload-create.1.md) as `create` does, and when standard error is a terminal, it shows the progress of the downloads there, before the command starts. Without `--rm`, the workload's ID goes to standard error first, as soon as it exists. Once the command has started, the workload and its files stay until you delete them, but you can read the files [only while the command runs](afakt-workload.1.md#description).

With `--rm`, `run` deletes the workload once the command has ended, for whatever reason. A crash or a power loss can still leave it behind as `lost`. The next `run` deletes such a workload, with its files and its log, before it starts its own.

`COMMAND` has the [network of a workload](afakt-workload.1.md#description), with or without an LLM profile:

- It can connect to any public address on the internet over TCP, and send there everything that it can read in the workload.
- It can't connect to your Mac or to private networks, except to a target that you pass with [`--allow-private`](#options).
- The image has to bring the programs and the CA roots that it needs.

Without `-i`, the command reads an empty input. Pass `-i` to forward standard input, and add `-t` to give the command a terminal.

### Without a command

With `--image`, you can leave out `COMMAND`. The main process is then the image's own command: its `ENTRYPOINT`, then its `CMD`. A shell or an interpreter such as `python` ends at once on an empty input, so add `-it` to work in one.

An image can lack both. `run` then fails with `the image has no command of its own: give one after --`, before the virtual machine starts, and returns 125.

A workload runs as user 1000, so the program can't write to folders that the image makes writable only by another user. It can write to `/workspace`, `/tmp` and its home folder if the image gives that user a writable one. For example, run `afakt workload run --local --image redis:8-alpine -- redis-server --dir /workspace` to save Redis data in `/workspace`.

### With a terminal

With `-it`, the command gets a terminal of your window's size, and it follows when you resize the window. Its `TERM` is yours, or `dumb` if you have none. Standard output and standard error of the command arrive together on standard output. `-t` needs `-i`, and your standard input has to be a terminal. In a script, leave `-t` out.

Once the command has started, your terminal is in raw mode until `run` ends. Every key goes to the command, also `Ctrl+C`, `Ctrl+Z`, `Ctrl+P`, and `Ctrl+Q`:

- `Ctrl+C` sends `INT` to the program in the foreground of the command's terminal, so a `sleep` ends with status 130.
- `Ctrl+Z` stops the program in the foreground. A shell in the command brings it back with `fg`. If `COMMAND` itself stops, it goes on at once, because no shell is there to continue it.

`run` has no keys to leave it, so for a workload that doesn't answer, close the terminal or end `afakt` from a second one.

A closed terminal sends the command `HUP`. A command that still runs 10 seconds later gets `KILL`.

`run` puts your terminal's mode back before it ends. It can't do that after a `kill -9`, `kill -HUP`, or `kill -QUIT` of `afakt`. Full-screen programs often change other settings of the terminal, such as its screen and its cursor. `run` doesn't undo those, so they stay if something kills such a program. In both cases, type `reset` and press Enter. If the window still shows the program's screen, run `tput rmcup` too.

### Interrupts and disconnects

With `-i` alone, `Ctrl+C` is still a signal, and a read error on standard input ends the command. With `-t`, `Ctrl+C` is a signal only until the command has started, and then [a key](#with-a-terminal).

A first interrupt (`Ctrl+C`) or `SIGTERM` to `run` goes to the command, and `run` keeps waiting. After a `SIGTERM`, `run` also kills a command that hasn't ended 10 seconds later. A second signal stops the wait, and the [supervisor](afakt-workload.1.md#description) stops the command as after a disconnect. With `--rm`, `run` deletes the workload at once instead, without waiting for the command to end.

Without `-t`, the command is the first process in its container, so it ignores a signal that it doesn't handle. A `sleep` doesn't end on `Ctrl+C`, while a shell script that traps `INT` does. An interrupt also goes to the programs that the command started, and a `SIGTERM` only to the command itself. With `-t`, a small program of `afakt` is the first process. It passes both signals to the command and the programs in its process group.

A `SIGHUP`, `SIGINT`, or `SIGTERM` that arrives while the images download or the virtual machine boots stops `run`, which then deletes the workload, with or without `--rm`. A `run` under `nohup` ignores `SIGHUP`.

If `run` ends before the command does, for example because you closed the terminal, the supervisor stops the command. It does the same when the connection to `run` drops. If the command hasn't started yet, the supervisor deletes the workload, with or without `--rm`. Otherwise the command gets `TERM`, or `HUP` if it has a terminal, and `KILL` 10 seconds later if it still runs. With `--rm`, the supervisor then deletes the workload. Without it, the workload stays with its files, and [`list`](afakt-workload-list.1.md) shows it. This differs from `docker run`, which leaves the container running.

If the command still runs 40 seconds after `run` ended or its connection broke, the supervisor has the workload save its disks, and turns the virtual machine off. Without `--rm`, the workload is `lost` then. Every command in it ends, and `afakt` can't give you the exit status. If the save fails, you also lose writes that weren't on its disks yet. Its files stay until you delete it.

## Arguments

`COMMAND`, `ARG`
: The main process and its arguments, or the arguments of the image's `ENTRYPOINT`, run without a shell. Put `--` before them. With `--image`, you can leave them out to run the image's own command. The limits are those of [`create`](afakt-workload-create.1.md#arguments). A command that isn't UTF-8 or is over the size limit fails at once, with status 125 and `the command must be UTF-8 and at most 32 KiB: invalid argument`.

## Options

`-i`, `--interactive`
: Pass standard input to the command.

`-t`, `--tty`
: Give the command a terminal. It needs `-i` and a terminal on standard input. See [With a terminal](#with-a-terminal).

`--disk NAME=SIZE`
: Set the size of `workspace` or `scratch`, as in `--disk workspace=64GiB`. The home folder is on `scratch`. Give the option once per disk.

  Sizes use `B`, `KiB`, `MiB`, `GiB`, or `TiB` and can have a decimal fraction. Give a size above zero and at most 1 TiB.

  The size rounds up to a power of two, starting at 2 GiB. The defaults are 32 GiB for `workspace` and 64 GiB for `scratch`.

`--allow-private ADDRESS:PORT`
: Allow TCP connections from this workload to a private IPv4 address (`10.0.0.0/8`, `172.16.0.0/12`, or `192.168.0.0/16`) and a nonzero port, such as `10.0.0.5:5432`. Repeat the option for more targets. The same limits apply as in [`create`](afakt-workload-create.1.md#options).

`--image REF`
: Use the container image `REF`, with the same rules and limits as [`create`](afakt-workload-create.1.md). A `REF` that isn't a valid name fails with status 125 and `invalid image reference; e.g. debian:stable: invalid argument`. A start from [afakt's private image](afakt-workload-create.1.md#afakts-private-image) needs `afakt server`, also when the image is in the cache, and has the errors that `create` lists, with status 125.

`--llm-profile NAME`
: Let the command use a model through the afakt server, with a plain `NAME` for Claude Code, `codex:NAME` for Codex, or `agy:NAME` for `agy`, and the same rules and errors as [`create`](afakt-workload-create.1.md#options), including `model-socket-missing` if the local `link.sock` is missing or not private to you.

`--local`
: Run the workload on this Mac, without a worker. Required.

`--rm`
: Delete the workload and its files after the command ends.

## Exit status

`run` returns the exit status, or exit code, of the main process, whether that's your `COMMAND` or the image's own. A command killed by a signal returns 128 plus the signal number.

`2`
: A second interrupt stopped the wait, or a `SIGHUP`, `SIGINT`, or `SIGTERM` arrived before the command started. That's also the status when some of the workload's files are still there afterward. The error then says so, as for `125`.

`125`
: `afakt` failed, such as when the workload didn't start, someone deleted it, or the command line is wrong. If the workload didn't start or ended by itself, the error has the reason, unless something killed the workload's supervisor. The error of a failed start also has the path of [its log](afakt-workload.1.md#files). With `--rm`, it's also the status when some of the workload's files are still there afterward. The error then says which folder they're in, why, and which command deletes them. It's the status too when the disk for workloads has less than 10 GiB free. The error is then `mac-disk-full` and says how much is free, and `run` hasn't downloaded anything or printed an ID. `afakt` counts only the space that's free right now. Finder can show more, because it includes what macOS expects to reclaim.

`126`
: The command exists but can't run.

`127`
: The command isn't found.

`137`
: The main process ended with status 137. Standard error warns that the workload may have run out of memory. If `--rm` fails, `run` reports the cleanup error and returns 125.

A command can itself exit with 125, 126, or 127, and `run` passes that status on. The status alone doesn't tell it apart from the same one from `run`. When `afakt` fails, it also prints an `error:` line on standard error.

## Known limits

- The guest holds up to 16 MiB of output that `run` hasn't read yet. After that, the command waits. You can't read the output again later. If the workload's [system disk](../../../explanation/workloads/storage.md#disks) is full, some output can be missing, and `run` then returns 125.
- After a `kill -9` of `afakt` during the download of the images, the workload's folder stays in `~/Library/Application Support/dev.afakt/state/` or in the [workload folder that you selected](afakt-workload.1.md#files). [`list`](afakt-workload-list.1.md) shows it as `lost`, and [`delete`](afakt-workload-delete.1.md) removes it. With `--rm`, the next `run` removes it too.

## Examples

Run a command and don't keep anything:

```sh
afakt workload run --local --rm -- sh -c 'echo hi; exit 7'
```

Clone a public repository into a new workload, with the Git of the Alpine image:

```sh
afakt workload run --local --rm -- sh -c 'git clone --depth 1 https://github.com/octocat/Hello-World.git /workspace/Hello-World && git -C /workspace/Hello-World log --oneline'
```

Pass standard input to a command:

```sh
echo hi | afakt workload run --local -i --rm -- cat
```

Work in a shell of a new workload, and delete the workload after `exit`:

```sh
afakt workload run --local -it --rm -- sh
```

Run a command in Debian:

```sh
afakt workload run --local --rm --image debian:stable -- apt --version
```

Run an image with an entry point. Here, the entry point of `alpine/curl` runs `curl --version`:

```sh
afakt workload run --local --rm --image alpine/curl -- --version
```

Run an image's own command. The `hello-world` image prints a greeting:

```sh
afakt workload run --local --rm --image hello-world
```

Keep the workload for ten minutes after the work is done, so that you can still read its files with `exec` from another terminal:

```sh
afakt workload run --local -- sh -c 'echo done > /workspace/result; sleep 600'
```

While that command sleeps, read the file in the other terminal, with the ID that `run` printed:

```sh
afakt workload exec --local ID -- cat /workspace/result
```

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-create(1)](afakt-workload-create.1.md), [afakt-workload-list(1)](afakt-workload-list.1.md), [afakt-workload-delete(1)](afakt-workload-delete.1.md), [When something fails](../../../guides/when-something-fails.md)

For the command that uses the server's Unix socket, see [af-next-workload-run(1)](../af/af-next-workload-run.1.md).
