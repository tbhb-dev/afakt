---
type: Guide
title: When something fails
description: Find out what an error of afakt means and what to do, starting from what you see.
tags: [afakt, workloads, troubleshooting]
x-afakt-id: 01map8cbkef4wrszn6k72yjkfd
x-afakt-guide-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T09:26:44Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# When something fails

To troubleshoot a problem, look for the error or the behavior that you see. Each link goes to a page with the cause and what to do.

## The server doesn't start

| What you see | Go to |
| --- | --- |
| `address already in use` | [Another program uses the server's port](../../knowledge/engineering/faults/server-port-taken.md) |
| `server-already-running` | A server with the same database runs already. Use that one, or stop it first |
| An error with the path of a socket file, which says that nothing answers there | [A killed server leaves its socket file behind](../../knowledge/engineering/faults/socket-left-behind.md) |
| `file is not a database` | [Something damages the server's database file](../../knowledge/engineering/faults/database-file-damaged.md) |
| The database is newer than this afakt | [The server is older than its database](../../knowledge/engineering/faults/server-older-than-database.md) |

## A command can't use the server

| What you see | Go to |
| --- | --- |
| `server-unreachable` or `server-stopped` | [The server process crashes](../../knowledge/engineering/faults/server-crash.md). If you haven't started one, run [`afakt server start`](../reference/commands/afakt/afakt-server-start.1.md) |
| `version-mismatch` | [The running server is older than afakt](../../knowledge/engineering/faults/server-older-than-afakt.md) |
| `secret-store-locked` | [The Mac locks its keychain](../../knowledge/engineering/faults/keychain-locked.md), or [asks again](../../knowledge/engineering/faults/keychain-asks-again.md) for permission |
| A window of macOS that asks about `afakt` and an item in the keychain | [The keychain asks again](../../knowledge/engineering/faults/keychain-asks-again.md) |

## A workload doesn't start

| What you see | Go to |
| --- | --- |
| `image-registry-unreachable` | [The image registry doesn't answer](../../knowledge/engineering/faults/image-registry-unreachable.md) |
| `image-download-slow` | [The image download is too slow](../../knowledge/engineering/faults/image-download-slow.md) |
| `mac-disk-full` | [The Mac's disk fills up](../../knowledge/engineering/faults/mac-disk-full.md) |
| `mount the image disk` | [Something damages an image's disk](../../knowledge/engineering/faults/image-disk-damaged.md) |
| `the workload ended`, with a reason and a log's path | [A workload fails to start](../../knowledge/engineering/faults/guest-boot-fails.md) |

## A command in a workload fails

| What you see | Go to |
| --- | --- |
| Status 137 | [A workload runs out of memory](../../knowledge/engineering/faults/workload-memory-full.md), or [its main process ended](../../knowledge/engineering/faults/main-process-ends-first.md) |
| Nothing for 60 seconds, and then that the workload doesn't answer | [A workload's guest stops answering](../../knowledge/engineering/faults/guest-stops-answering.md) |
| `the connection to the guest was lost` | [A workload ends while a command is using it](../../knowledge/engineering/faults/workload-ends-during-command.md) |
| `I/O error` or `no space left on device` | [The system disk](../../knowledge/engineering/faults/system-disk-full.md) or [the workspace](../../knowledge/engineering/faults/workspace-full.md) is full |
| `connection reset by peer` from a program that uses the network | [A workload can't reach a server](../../knowledge/engineering/faults/destination-unreachable.md) |
| The workload is `lost` | [Its supervisor crashed](../../knowledge/engineering/faults/supervisor-crash.md), or [the Mac restarted](../../knowledge/engineering/faults/mac-restarts.md) |

## An agent can't use its model

| What you see | Go to |
| --- | --- |
| `Failed to authenticate. API Error: 401` | [The model provider refuses a secret](../../knowledge/engineering/faults/provider-refuses-secret.md) |
| `You've hit your 5-hour limit` | [An account reaches its usage limit](../../knowledge/engineering/faults/usage-limit-reached.md) |
| `upstream-unreachable` | [The model provider doesn't answer](../../knowledge/engineering/faults/provider-unreachable.md) |
| `server-unavailable` | [The server is away](../../knowledge/engineering/faults/server-away-during-request.md). If it runs, [its socket for model requests is missing](../../knowledge/engineering/faults/model-socket-missing.md) |

## Cleaning up fails

| What you see | Go to |
| --- | --- |
| `delete` can't remove a folder | [afakt can't delete a workload's files](../../knowledge/engineering/faults/files-undeletable.md) |
| `list` warns about a folder, or shows a workload that you didn't get an ID for | [Something ends a create partway](../../knowledge/engineering/faults/create-interrupted.md) |
| No cursor, or keys that work differently | [A killed program leaves the terminal changed](../../knowledge/engineering/faults/terminal-left-changed.md) |

If nothing here fits, search the [list of all faults](/knowledge/engineering/faults/).
