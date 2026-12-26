---
type: CLI Reference
title: afakt-workload-exec(1)
sidebar:
  label: afakt workload exec
  order: 6.2
description: Run a command in a workload and return its exit status.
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

# afakt-workload-exec(1)

## Name

afakt-workload-exec - run a command in a workload

## Synopsis

```text
afakt workload exec --local [-i [-t]] ID -- COMMAND [ARG...]
```

## Description

Runs `COMMAND` in the workload's container and waits for it to finish. Its standard output and standard error go to those of `exec`. A workload whose main process has ended takes no more commands.

`COMMAND` runs directly, without a shell, and starts in `/workspace`. `exec` doesn't use the image's `ENTRYPOINT`. To use pipes, variables, or redirection inside the workload, run `sh -c`. It runs as user 1000, without capabilities, and it can't gain any, so `sudo` doesn't work. `HOME` comes from the user's entry in the image's `/etc/passwd`.

`exec` returns the status of `COMMAND` when its first process ends, after it has read the rest of the output for up to 1 second. Processes that the command left running stay until the workload's container ends, and you don't see what they print later. If one of them keeps printing faster than you read, `exec` can take longer to return. Press Ctrl-C to leave.

The guest holds up to 16 MiB of output that `exec` hasn't read yet. After that, the command waits. If the workload's [system disk](../../../explanation/workloads/storage.md#disks) is full, some output can be missing, and `exec` then fails.

The command doesn't receive your environment variables. It reads an empty input unless you give `-i`.

### Waiting for the workload

`exec` needs a running workload. A lost workload can't run one, and the error gives the reason, if afakt knows it, and the `delete` command that removes it. While the images download, `exec` fails with `still booting`, so try again later. While the virtual machine boots, `exec` waits up to 60 seconds for it. See [afakt-workload-delete(1)](afakt-workload-delete.1.md).

A running workload can stop answering for a while, such as when your Mac is under heavy load. `exec` waits up to 60 seconds for an answer. Then it fails and says that the workload is running and doesn't answer. It hasn't started `COMMAND`, and the workload keeps running, so try again later. Press Ctrl-C to stop waiting earlier.

### Interrupts and disconnects

An interrupt (`Ctrl+C`) or a `SIGTERM` to `exec` goes to `COMMAND` and the programs that it started. After 3 seconds, `exec` kills them if `COMMAND` hasn't ended. A second signal kills them at once.

Some programs in the background keep running:

- A program that a script starts with `&` ignores `Ctrl+C`. If `COMMAND` is still there after 3 seconds, this program ends with it.
- A program that starts with `setsid` gets none of these signals.
- Once `COMMAND` has ended, whether by itself or by a signal, `exec` sends no more signals. What still runs then goes on.

With `-i`, `exec` sends no more input after an interrupt, not even the end of the input. That keeps a command such as `cat > new && mv new save` from replacing a good file with a part. `exec` handles a lost connection and a failure to read your input in the same way. If it hadn't sent the end yet, the error says that the command `got only a part of its input`.

If the signal arrives before the workload has said that the command runs, the error is `stopped waiting: the command may have run in the workload`. Before it returns, `exec` kills `COMMAND`, in case the workload has started it. This can take 1 second, and a second signal ends it at once.

In these cases, `COMMAND` can still be running when `exec` returns:

- The workload doesn't answer in that second.
- Both signals arrive within a millisecond.
- Your Mac is so busy that the workload gets the request to start `COMMAND` over 0.1 seconds after the signal.

When the client leaves before the supervisor gets an answer to a sent request, the supervisor queues a cancel notice until it can write it or the connection ends.

After the workload reports that `COMMAND` runs, closing the terminal or a crash in afakt leaves the command running, and you lose the rest of its output. See [how `run` handles a disconnect](afakt-workload-run.1.md#interrupts-and-disconnects).

### Replace a file

In a pipe, `exec` can't tell whether the program before it finished or failed. Either way, its input ends, and so does the command's. Write to a new file first, and put it in place with a second `exec`. Join the two with `&&`, after `set -o pipefail`:

```sh
set -o pipefail
make-data | afakt workload exec -i --local "$id" -- sh -c 'cat > /workspace/data.new' &&
  afakt workload exec --local "$id" -- mv /workspace/data.new /workspace/data
```

For an archive, unpack it into a new folder, and swap the folders with the second command. Not every program notices that its input is incomplete:

- `tar x` returns 0 if the archive stops between two files.
- `git fast-import` and `git apply` can accept a part, too.
- `git clone` of a bundle fails.

## Arguments

`ID`
: The ID that `afakt workload create` printed.

`COMMAND`, `ARG`
: The program to run and its arguments. Put `--` before them, so that `afakt` doesn't read their options as its own. They must be UTF-8 without a zero byte, and take less than 64 KiB together. The limit for the number of words is 4,096.

## Options

`--local`
: Run the workload on this Mac, without a server. Required.

`-i`, `--interactive`
: Pass your standard input to the command. The command's input ends 0.1 seconds after yours, so that an interrupt can still arrive first.

`-t`, `--tty`
: Give the command a terminal that matches your window and resizes with it. Needs `-i` and a terminal on standard input. `TERM` defaults to `dumb`. Standard output and standard error both arrive on standard output, and your terminal stays in raw mode until the command ends. To leave a command that stops answering, press Ctrl-P and then Ctrl-Q ([see `shell`](afakt-workload-shell.1.md)), which kills the command if the workload responds and exits with status 2.

## Exit status

`exec` returns the exit status, or exit code, of `COMMAND`. A command killed by a signal returns 128 plus the signal number.

`exec` also returns 1 when it can't run the command, such as when the workload doesn't exist or doesn't answer for 60 seconds, or when its main process has ended. That's also the status if the workload ends by itself. The error then gives the reason if the workload's log has one. If the error says that `the command may have run in the workload, at least in part`, check what `COMMAND` did before you run it again. Only a refusal from the workload or a request that wasn't sent proves it didn't start. An error from the `health` check can also say that the workload is from another version of `afakt`, with the command that deletes it. After an interrupt or `SIGTERM`, `exec` returns 2.

`137`
: The command ended with status 137. This happens if the main process ends and takes the command with it. `exec` checks for the main process's exit record for up to one second. It reports the main process's status if it finds the record. Otherwise, it warns that the workload may have run out of memory and shows how to check with `dmesg`.

If the command can't start in the workload, the status is one of these, with a line from [afakt-launch(8)](afakt-launch.8.md) on standard error:

`125`
: The launcher couldn't set up the command, such as when a program in the workload has removed the permission to enter `/workspace`.

`126`
: The program exists, but can't run.

`127`
: The program or `/workspace` doesn't exist.

## Examples

Show the kernel version:

```sh
afakt workload exec --local "$id" -- uname -r
```

Use a shell inside the workload:

```sh
afakt workload exec --local "$id" -- sh -c 'ls / | wc -l'
```

Send a file to a command in the workload:

```sh
afakt workload exec -i --local "$id" -- sha256sum <notes.txt
```

Start an interactive editor in a running workload:

```sh
afakt workload exec -it --local "$id" -- vi README.md
```

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-shell(1)](afakt-workload-shell.1.md), [When something fails](../../../guides/when-something-fails.md)
