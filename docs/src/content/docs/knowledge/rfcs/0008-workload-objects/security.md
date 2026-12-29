---
type: RFC Page
title: Security
description: The files that each boot takes fresh from outside the kept disks, the home folder that now survives, and rights that a change adds.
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

The virtual machine stays the boundary. The host never mounts a disk that a guest wrote, and each disk goes to one virtual machine at a time. What changes is what an instance inherits: **the next boot now sees what an earlier one wrote,** and an earlier launch may have run as root.

Until now, a new home folder for each launch kept planted hooks out, and a root filesystem didn't outlive its workload. Trials of the command list planted files during a launch and checked the same launch. They showed nothing about the next one.

## Files that a boot takes fresh

Each of these comes from outside the kept disks, and is read-only in the container. The guest agent mounts it before any process of the container starts.

| Files | Paths | From |
| --- | --- | --- |
| `af`, with its command check | `/usr/local/bin/af` | The image's read-only disk |
| The harness, and everything else under `/opt` | `/opt` | The image's read-only disk |
| Claude Code's managed settings | `/etc/claude-code` | A folder in memory that the guest agent fills. Empty, if afakt has nothing to put there |
| afakt's settings, hooks, instructions, and MCP servers for Claude Code | `/etc/afakt/claude` | A folder in memory, filled from the launch's stored files |
| Codex's system settings and requirements, with its hooks and MCP servers | `/etc/codex` | A folder in memory, filled from the image's files and the launch's stored ones |
| `agy`'s settings that afakt writes for the system, if it has a place for them | None found yet | [A trial](trials.md) |
| afakt's own entries that a harness reads from the home folder: Codex's `config.toml` and `auth.json`, `agy`'s files under `.gemini`, and `.claude.json` | In the home folder | Stored content and the image. The guest agent replaces each file before the harness starts, without following a link. **It isn't read-only**, so no restriction rests on it |
| Files of a launcher with owner `root` | As the spec names them | Stored content, in memory |
| `/input` and `/context` | As today | Stored content, on the guest's own disk |
| `/.afakt`, `passwd`, `group`, `hosts`, `resolv.conf`, and the certificates | As today | Memory, as today |

The guest's own system, with its kernel and agent, is new at every boot too. The kept disks hold only containers' files.

The servers that afakt names for a harness are in these files: `/etc/afakt/claude/mcp.json` with `--strict-mcp-config` for Claude Code, and the allowlist in `/etc/codex/requirements.toml` for Codex, whose entry in the home folder only says where the server is. afakt starts each harness by its full path under `/opt`, because the links in `/usr/local/bin` are in the kept layer.

A whole folder gets one mount, so a file that an agent added inside it is hidden. `/etc/claude-code` matters even when afakt writes nothing there: a file that root planted there would count as the system's own settings.

## How a mount wins

The kept layer lies under the container's root. A file that the agent put at one of these paths is hidden under a mount. A link or a file on the way to a path is the harder case: a symbolic link at `/etc` would carry the mount, or the harness's read, somewhere else.

- **The guest agent resolves each path from the container's root without following any link,** and checks that each folder on the way is a real folder that `root` owns, and that only `root` can write.
- **If a check fails, the instance doesn't start,** with the reason `protected-path-changed` and the path. afakt changes nothing on the kept disk. A person can then delete the workload, or change its image, which replaces the root filesystem.
- **A mount point can't be renamed or removed.** Only `root` can move a folder on the way to it aside. In the running instance, that's the reason for the next section.

## What the mounts don't cover

The harness, `af`, and each hook run with programs from the root filesystem: the dynamic loader, the C library, `/etc/ld.so.preload`, the shell that the hook's command runs in, and the programs on `PATH`. **Those come from the kept layer.** An instance that had root can change any of them, and a later instance with a restriction would run them.

Recommendation (proposed, [question 6](index.md#questions)): **for a profile with restrictions, the server refuses root, the `privileged` preset, the Docker add-on, and any security setting without `no_new_privileges`,** so that no `sudo` in an image can raise rights. The restrictions are `allowed_commands`, `denied_tools`, and `repository_settings` with `text` or `none`. Then no instance of that workload had a way to change these programs, short of a flaw in the kernel.

A conversation can gain a restriction after it ran as root. For that case, the server records that root has written the workload's root filesystem. afakt then accepts the change, and each launch result and the status say that the restriction isn't assured, with the condition `RestrictionsNotAssured`. A new image gives a new root filesystem and clears the record.

The other choices are a fresh root filesystem for each restricted launch, which loses installed packages, or running the harness from a fresh image with the kept files mounted beside it. The second is a large change to how a container starts.

A person's `afakt workload debug` runs as root, so it sets the same record.

## The home folder

The home folder now survives. It has settings, hooks, plugins, shell startup files, and conversations. An agent can change any of them.

- **A harness with a restriction doesn't read settings from the home folder** where it has a switch. The design's rendering keeps restrictions in the harness's arguments and in files of `root`.
- **A file that the harness reads anyway** can widen or break a restriction. Some harnesses take the environment of the shell from the user's startup files, so a function in `.bashrc` could replace an allowed command.
- **Without a restriction, what an agent plants runs.** An agent can leave a hook that its next launch runs. It's the same agent with the same rights, until a change adds some.
- **A restriction works for a harness and mode only after a trial** of the real program in this way: plant settings, hooks, plugins, and shell startup files in one instance, also as root, and check every restriction in the next one. Until a harness passes, afakt refuses that restriction for a conversation, and for a task's continuation.

The last rule extends the existing [`unshown-restriction`](../../../../../requirements/server/unshown-restriction.yaml) requirement. Today's trials stay as they are and count for the first launch of a new workload only.

## Rights that a change adds

A conversation can gain rights. **Those rights reach whatever an earlier launch left on its disks,** including a script, a hook, or a build file that planted something for later. The operator knows this and accepts it. afakt doesn't try to clean the disks.

## Other effects

- **A hostile first launch reaches its own later launches.** The attacker and the victim are the same agent, until a change adds rights.
- **Another task or conversation never gets a home folder or root filesystem.** It gets only a workspace's `/workspace`, and afakt treats those files as input that nobody checked.
- **A person's `exec` in a conversation's workload leaves files** that the agent's next launch sees. The record of the command says who ran it.
- **A restored copy is checked** against the server's record before a disk attaches, as today.
