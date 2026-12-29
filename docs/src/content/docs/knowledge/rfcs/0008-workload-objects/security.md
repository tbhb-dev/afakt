---
type: RFC Page
title: Security
description: The files that each boot takes fresh from outside the kept disks, the home folder that afakt now keeps, and rights that a change adds.
x-afakt-id: 01mb1ab0g4e87t4qbb7fstmhfc
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, workloads, agents]
sidebar: {order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Security

The virtual machine remains the boundary. The host never mounts a disk that a guest wrote, and each disk goes to one virtual machine at a time. The difference is in what an instance inherits: **the next boot now sees an earlier one's writes,** and an earlier launch may have run as root.

Until now, a new home folder for each launch kept planted hooks out, and a root filesystem ended with its workload. Trials of the command list planted files during a launch and checked that same launch, so nobody knows yet what happens in the next one.

## Files that a boot takes fresh

Each file in the list comes from outside the kept disks, and is read-only in the container unless the row says otherwise. Before any process of the container starts, the guest agent mounts them all.

| Files | Paths | Source |
| --- | --- | --- |
| `af`, with its command check | `/usr/local/bin/af` | The image's read-only disk |
| The harness, and everything else under `/opt` | `/opt` | The image's read-only disk |
| Claude Code's managed settings | `/etc/claude-code` | A folder in memory that the guest agent fills. Empty, if afakt doesn't need settings there |
| Settings, hooks, instructions, and tool servers that afakt writes for Claude Code | `/etc/afakt/claude` | A folder in memory, filled from the launch's stored files |
| Codex's system settings, requirements, hooks, and tool servers | `/etc/codex` | A folder in memory, filled with the image's files and the launch's stored ones |
| System settings of `agy` | afakt knows of no such path | [A trial](trials.md) has to find one |
| afakt's entries that a harness reads from the home folder, such as `config.toml` and `auth.json` of Codex, the files of `agy` under `.gemini`, and `.claude.json` | In the home folder | Stored content and the image. The guest agent replaces each file before the harness starts, without following a link. **It isn't read-only,** and no restriction rests on it |
| Files of a launcher with owner `root` | As the spec gives them | Stored content, in memory |
| Read-only volumes that the server fills, such as an agent's input | Where the spec mounts them | Stored content. The second RFC says on which disk |
| `/.afakt`, `passwd`, `group`, `hosts`, `resolv.conf`, and the certificates | As today | Memory, as today |

`agy` is the gap. The guest's own system, with its kernel and agent, is new at every boot too, and kept disks have only the files of containers.

For Claude Code, the tool servers are in `/etc/afakt/claude/mcp.json`, which `--strict-mcp-config` makes the only source. For Codex, the allowlist in `/etc/codex/requirements.toml` limits them, and the entry in the home folder only says where the server is. afakt starts each harness by its full path under `/opt`, because the links in `/usr/local/bin` are in the kept layer.

A whole folder gets one mount, which hides any file that an agent added inside it. `/etc/claude-code` matters even when afakt doesn't write settings there, because a file that root planted would count as the system's own.

## Protection of the mounts

The kept layer lies under the container's root. A mount hides a file that the agent put at one of these paths. A link or a file on the way to the path is harder. With a symbolic link at `/etc`, the mount or the harness's read would go somewhere else.

- **The guest agent resolves each path from the container's root without following any link.** It also checks that each folder on the way is a real folder that `root` owns, and that only `root` can write.
- **If a check fails, the instance doesn't start,** with the reason `protected-path-changed` and the path. afakt leaves the kept disk unchanged. A person can then delete the workload, or change its image to get a new root filesystem.
- **The kernel refuses to rename or remove a mount point.** Only `root` can move a folder on the way to it aside. In the running instance, that's the reason for the next section.

## Programs from the kept layer

Mounts can't cover everything. The harness, `af`, and each hook run with programs from the root filesystem: the program loader, the C library, `/etc/ld.so.preload`, the shell that runs the hook's command, and the programs on `PATH`. **Those come from the kept layer.** Once it has root, an instance can change any of them, and a later instance with a restriction would run them.

Here, restrictions mean `allowed_commands`, `denied_tools`, and `repository_settings` with `text` or `none`. **For a profile with any of them, the server refuses root, the `privileged` preset, the Docker add-on, and any security setting without `no_new_privileges`** (proposed, [question 6](index.md#questions)). Without that setting, a `sudo` in the image could raise them. The run user can't change files that only `root` can write, so those programs are still the image's, short of a flaw in the kernel. That needs two more rules. First, the harness's `PATH` names only folders that `root` alone can write, and never one in the home folder, where an agent could put its own `git`. Second, an image that lets the run user write a folder with programs fails [the trial](trials.md) for restrictions.

What if a conversation gets a restriction after it ran as root? For that case, the server records that root has written the workload's root filesystem. afakt accepts the change, and the status and each launch result say that the restriction isn't assured, with the condition `RestrictionsNotAssured`. A new image gives a new root filesystem and clears the record. `afakt workload debug` runs as root too, and sets that record.

Other ways exist, such as a fresh root filesystem for each restricted launch, at the price of the installed packages. A harness that runs from a fresh image, with the kept files beside it, would hold even after root. That needs a large change to how a container starts.

## The home folder

The home folder now remains from one instance to the next, with its settings, hooks, plugins, shell startup files, and conversations. An agent can change any of them.

- **A harness with a restriction doesn't read settings from the home folder** where it has a switch for that. The design's rendering keeps restrictions in the harness's arguments and in files of `root`.
- **A file that the harness reads anyway** can widen or break a restriction. Some harnesses take the environment of their shell from the user's startup files. A function in `.bashrc` could then replace an allowed command.
- **Without a restriction, planted files run.** An agent can leave a hook that its next launch runs. It's the same agent with the same rights, until a change adds some.
- **A restriction works for a harness and mode only after a trial** of the real program. The trial plants settings, hooks, plugins, and shell startup files in one instance, also as root, and checks every restriction in the next one. Until a harness passes, afakt refuses that restriction for a conversation and for a task's continuation.

That extends the existing [`unshown-restriction`](../../../../../requirements/server/unshown-restriction.yaml) requirement. Today's trials don't change, and they count only for the first launch of a new workload.

## Credentials

An entry of `credentials` puts no secret into the workload. The server adds it to a request that matches, so nothing of it is on a kept disk. **What an instance can reach with it, any program in that instance can,** also one that an earlier instance left behind. The RFC on credentials has the limits for each entry.

## Added rights

A conversation can gain rights. **Those rights apply to whatever an earlier launch left on its disks,** including a script, a hook, or a build file that planted something for later. The operator knows this and accepts it. afakt doesn't try to clean the disks.

## Other effects

- **A hostile first launch affects its own later launches.** The attacker and the victim are the same agent, until a change adds rights.
- **Another task or conversation never gets the home folder or root filesystem.** It gets only a workspace's `/workspace`, and afakt treats those files as input that nobody checked.
- **A person's `exec` in a conversation's workload leaves files** that the agent's next launch sees. The record of the command says who ran it.
- **The worker checks a stored copy** against the server's record before it attaches a disk, as today.
