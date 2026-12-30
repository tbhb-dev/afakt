---
type: CLI Reference
title: afakt-workload-create(1)
sidebar:
  label: afakt workload create
  order: 6.1
description: Create a workload and print its ID.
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

# afakt-workload-create(1)

## Name

afakt-workload-create - create a workload and print its ID

## Synopsis

```text
afakt workload create --local [--disk NAME=SIZE] [--image REF] [--llm-profile NAME] [--repo PATH] [--allow-private ADDRESS:PORT]... [-- COMMAND [ARG...]]
```

## Description

Starts a new workload and waits until it can run commands. The workload's ID goes to standard output and progress goes to standard error, so a script can capture the ID on its own.

Programs in the new workload can connect to any public address on the internet over TCP. That's so with or without an LLM profile, and no option turns it off. Connections to your Mac and to private networks fail, except to a target that you pass with [`--allow-private`](#options). Programs can still send [everything that they can read](../../../../knowledge/engineering/security/threats/data-sent-out-by-a-guest.md) in the workload to a public server. The image has to bring the programs and the CA roots that they need. [`afakt workload`](afakt-workload.1.md#description) describes the network, its [limits](afakt-workload.1.md#known-limits), and the logs.

Without `--image`, the command uses afakt's Alpine base image from `ghcr.io`. With `--image REF`, it pulls any public image without a sign-in, or [afakt's private image](#afakts-private-image), using Docker naming rules: without a registry, `debian:stable` means `docker.io/library/debian:stable`, and no tag means `latest`. The command resolves a tag to a digest once and records both. Before booting the VM, it rejects missing images, other private images, and images without a build for this Mac's CPU. It also refuses an image whose `USER` is something other than `1000`, `1000:1000`, `root`, `0`, `root:root`, or `0:0`. An image without a `USER` works too. Commands run as user 1000 in each case, also in an image that names root. An image can have up to 256 variables, and its settings can take up to 31 KiB.

The command keeps every download by digest in `~/Library/Caches/dev.afakt/` and checks it again on each use. A later workload downloads only the parts that changed. For a container image given by digest, when the cache already stores its manifest and layers, the command doesn't use the network for that image, except for [afakt's private image](#afakts-private-image). It downloads the VM image and the container image together. If one download fails, the other stops too. When standard error is a terminal, one line there shows the progress of both.

The virtual machine's image belongs to the installed `afakt`: each version boots the one that its tests used, and a newer one comes with an update of `afakt`. It's one part of about 82 MB, so the first workload after such an update downloads the whole image. If neither the cache nor the registry has that image anymore, `create` fails and says to install a newer `afakt`.

`create` tries again if there's no connection, if it breaks, if no byte arrives for 30 seconds, or after the status 408, 429, or any from 500 on. It makes at most three tries for each part of an image. Each one continues where the last one stopped, if the registry supports that. If the registry accepts connections but doesn't send any data, that takes about 90 seconds. `create` then fails with `image-registry-unreachable` or `image-download-slow`. The whole download can take longer. The next run continues where a cut download stopped, unless another `create`, `run`, or [pull by the server](afakt-server-start.1.md) has cleaned the cache since then.

That folder has a limit of 50 GB, which you can't change. Once the new workload's disks are in place, `create` cleans the folder. It deletes what broken downloads left. If the folder is over the limit, it then deletes unused files in order of when `afakt` last used them, starting with the oldest, until the rest fits. A local workload protects its cached image disks and VM images while its supervisor runs. Once the supervisor ends, a later cleanup can delete those files if no other workload uses them. `create` skips the cleanup while another `create` or `run` is fetching. If the cleanup fails, `create` prints a warning and goes on. `afakt server` cleans its user's folder in the same way after each successful pull of afakt's private image.

Each time, `create` sets the mode of the workloads folder, its state folder, and the cache folder to `0700`, so other accounts can't open them. It does the same to the log folder, unless `AFAKT_STORAGE_ASSETS` or `storage.assets` names the workloads folder. That includes a folder that you name, and the command fails if it can't change a mode.

A `COMMAND` becomes the workload's main process. If the image has an `ENTRYPOINT`, `COMMAND` goes behind it, as in Docker: the entry point is the program, and `COMMAND` and `ARG` are its arguments. Without a `COMMAND`, neither the entry point nor the `CMD` of the image runs, and the workload waits for `exec` and `shell`.

`create` prints the workload's ID after the command starts, and doesn't wait for it to finish. A command that fails, or that the container can't find, still leaves a workload, which `delete` removes. When the command ends, the workload is `exited`, and `exec` reports the exit status. That status is 127 for a command that the container can't find and 126 for one that it can't execute.

The command doesn't get any input, and you can't see what it prints. Use [`run`](afakt-workload-run.1.md) for that.

If the terminal closes or `afakt` crashes while the images download, a `lost` workload stays, which `delete` removes. If that happens while the virtual machine boots, the workload starts anyway. In both cases, [`list`](afakt-workload-list.1.md) shows its ID. With `--repo`, closing the terminal stops the launch or the copy and deletes the workload.

### afakt's private image

`ghcr.io/tbhb-dev/afakt-workload-agents`, afakt's image with the agents, is private. `create` starts from it by tag or digest, and only through the [afakt server](afakt-server-start.1.md):

```sh
afakt workload create --local --image ghcr.io/tbhb-dev/afakt-workload-agents
```

Before the first use, [store a token in the server](afakt-secret-create.1.md#store-a-github-packages-token-through-the-server). The server has to run for each start, also by digest and also when the whole image is in the cache, because the server checks the signature of afakt's publishing workflow each time. It downloads only the parts that the cache doesn't have yet. `create` then takes the image with the digest in the server's answer, and no other, from its own cache, so run both with the same `HOME`. Starting this image without the server, or offline, doesn't work yet. On Linux, it doesn't start at all yet, because the server can't store the token there.

When standard error is a terminal, a line there says `The afakt server is downloading the image.`, also when the cache has the whole image. The server's download doesn't show progress.

Each error about this image starts with its name and says what to do:

| Error | Meaning |
| --- | --- |
| `server-unreachable` | No server answers |
| `server-timeout` | The server took more than 31 minutes |
| `server-stopped` | The server stopped before it answered |
| `image-token-missing` | The server has no usable token |
| `image-token-refused` | GitHub refuses the token, or its account can't read the package |
| `image-not-found` | There's no such tag or digest |
| `image-not-signed` | The server couldn't verify the publisher's signature |
| `image-pull-failed` | The download failed for another reason, which the server's log has |
| `image-cache-differs` | The server downloaded the image into [another cache](../../../../knowledge/engineering/faults/server-uses-another-cache.md) than the one that `create` reads |

An error of the server's secret store, such as `secret-store-locked`, has the image's name too. Its text still says that the server didn't create a secret, and the advice in it applies.

## Arguments

`COMMAND`, `ARG`
: The main process and its arguments, or the arguments of the image's `ENTRYPOINT`, run without a shell. Put `--` before them. Together they must be UTF-8 and at most 32 KiB. `afakt` counts the size in JSON, where a quote, a backslash, or a line break takes two bytes, and `<`, `>`, `&`, and most other control characters take six. That way, a shorter command can be over the limit too. `create` then fails at once with `the command must be UTF-8 and at most 32 KiB: invalid argument`, and makes nothing. The limit for the number of words is 4,096. `afakt` keeps them in the workload's private state, where [`view --show-command`](afakt-workload-view.1.md) reads them, but they're visible in the Mac's process list while `create` runs.

## Options

`--disk NAME=SIZE`
: Set the size of `workspace` or `scratch`, as in `--disk workspace=64GiB`. Give the option once per disk. Sizes use `B`, `KiB`, `MiB`, `GiB`, or `TiB` and can have a decimal fraction. Give a size above zero and at most 1 TiB. The size rounds up to a power of two, starting at 2 GiB. The defaults are 32 GiB for `workspace` and 64 GiB for `scratch`. The home folder uses `scratch`.

`--allow-private ADDRESS:PORT`
: Allow TCP connections from this workload to a private IPv4 address (`10.0.0.0/8`, `172.16.0.0/12`, or `192.168.0.0/16`) and a nonzero port, such as `10.0.0.5:5432`. Repeat the option for more targets. The Mac's own addresses, private IPv6, `100.64.0.0/10`, loopback, and link-local addresses stay refused.

`--image REF`
: Use the container image `REF` instead of afakt's Alpine base image. It has to be public, unless it's [afakt's private image](#afakts-private-image). Names without a registry default to `docker.io`, single names there get `library/`, and no tag defaults to `latest`. A `REF` that isn't a valid name fails with `invalid image reference; e.g. debian:stable: invalid argument`. No workload is left, only the folders and empty disks that a first start makes.

`--llm-profile NAME`
: Let programs in the workload use a model through the afakt server. A plain `NAME`, such as `primary`, selects the Claude Code profile `claude-code:NAME`. `codex:NAME`, such as `codex:primary`, selects a Codex profile, and `agy:NAME`, such as `agy:primary`, selects an `agy` profile. First, `create` asks the server to load the profile's secret. The keychain can show a prompt for that, so `create` gives the server up to 45 seconds. Without a ready profile, it stops before it makes a folder or downloads an image. afakt never gives the workload the credential. The model connection is apart from the connections to public addresses, which work with or without this option. With it, programs can also send the model provider [everything that they can read](../../../../knowledge/engineering/security/threats/data-sent-out-by-a-guest.md), even to somebody else's account there. [`afakt workload`](afakt-workload.1.md#description) describes what its programs get.

  The default image has no Claude Code, Codex, or `agy`. Choose an image that has the program with `--image`, such as [afakt's private image](#afakts-private-image). For Codex, the image also needs `config.toml` and an inert `auth.json` that send requests to `https://llm.afakt.internal` with the placeholder. Leave `tokens.account_id` out of `auth.json`. The gateway adds the account header for the provider.

  `codex exec` only starts in a Git repository. In an empty `/workspace`, add its own option for that: `codex exec --skip-git-repo-check "PROMPT"`. An interactive `codex` starts without it.

  The server has to run on this Mac, for as long as the workload uses the model. Give it the same `AFAKT_STORAGE_ASSETS` as `create`, which has to be an absolute path here. The profile can't change later.

`--local`
: Run the workload on this Mac, without a worker. Required.

`--repo PATH`
: Copy the checked-out commit of the Git repository at `PATH` into `/workspace`. You can't combine this option with a `COMMAND` after `--`. Leave out the command and use [`exec`](afakt-workload-exec.1.md) or [`shell`](afakt-workload-shell.1.md) instead.

  The checked-out commit goes into the workload with its history, under the same IDs, so `git log`, `git blame`, and `git diff` work there. That includes each earlier file and commit message, with any secret in them, and the name and email address of each author and committer. `HEAD` points straight at the commit. The copy doesn't have a branch or a remote. Uncommitted, untracked, and ignored files, stashes, other branches, tags, and the repository's settings stay on this Mac. Submodules are empty folders, and Git Large File Storage (LFS) files are only pointers.

  `create` can't copy a repository that's shallow or lacks objects of the history, such as some partial clones. It then fails before it starts a workload. `git fetch --unshallow` gets the rest of a shallow one. For a partial clone, use a full clone.

  Any program in the workload can send everything in the copy to any public server. With `--llm-profile`, the model provider can get it too, even in somebody else's account. Programs in the workload can follow the repository's own settings. In the agent image, Claude Code starts its hooks and Model Context Protocol (MCP) servers without a question.

  Requires Git 2.45.0 or newer on this Mac, and `sh` and `git` in the container image. Standard error shows the copied commit ID, the bundle size, and up to 10 quoted submodule paths that it left out. If the copy fails or a signal interrupts it, `create` deletes the workload and doesn't print an ID. If deleting it also fails, the error includes the workload's ID and the `delete` command.

  With `--repo`, closing the terminal stops the launch or copy and deletes the workload, unlike `create` without `--repo`.

## Exit status

`0`
: `afakt` created the workload. Its command might already have ended.

`1`
: The workload didn't start. The error has the reason, unless something killed the workload's supervisor. If the workload's supervisor had started, the error also has the path of its log, which [stays for a while](afakt-workload.1.md#files). The workload's folder is gone, or the error says which command deletes it. `create` also refuses to start a workload when the disk for workloads has less than 10 GiB free. The error is then `mac-disk-full` and says how much is free, and `create` hasn't downloaded anything. `afakt` counts only the space that's free right now. Finder can show more, because it includes what macOS expects to reclaim.

  With `--llm-profile`, `server-unreachable` means that no server answers, `profile-not-found` that it has no such profile, and `profile-not-ready` that it can't use the profile's secret. That last error ends with the reason, such as `secret-store-locked`. `model-socket-missing` means that the local `run` folder or `link.sock` is missing or not private to you. Leave the server running, and run `create` with the server's value of `AFAKT_STORAGE_ASSETS`, or without the variable if the server has none. [The fault page](../../../../knowledge/engineering/faults/model-socket-missing.md#what-to-do) covers the other causes. `version-mismatch` means that the server and `afakt` have different versions, and `afakt` can't read the server's answer. The message says what to do.

`2`
: An interrupt or `SIGTERM` stopped `create`, which deleted the workload.

## Examples

Create a workload and keep its ID in a variable:

```sh
id=$(afakt workload create --local)
```

Run one command as the workload's main process:

```sh
id=$(afakt workload create --local -- sh -c 'echo done > /workspace/result; sleep 600')
```

Create a workload from Debian:

```sh
id=$(afakt workload create --local --image debian:stable)
```

Create a workload with a copy of the current repository's checked-out commit in `/workspace`:

```sh
id=$(afakt workload create --local --repo .)
```

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-run(1)](afakt-workload-run.1.md), [afakt-workload-exec(1)](afakt-workload-exec.1.md), [afakt-workload-delete(1)](afakt-workload-delete.1.md), [When something fails](../../../guides/when-something-fails.md)
