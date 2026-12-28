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

To troubleshoot a problem, look for the error or the behavior that you see. Each link goes to a page with the cause and what to do. You can also paste a whole line from the terminal into the search of the [list of all faults](/knowledge/engineering/faults/).

## The server doesn't start

| What you see | Go to |
| --- | --- |
| `address already in use` | [Another program uses the server's port](../../knowledge/engineering/faults/server-port-taken.md) |
| `server-already-running: another afakt server uses this database` | Use the server that runs already, or stop it first |
| `server-already-running: a program answers on this socket` | Another server has the same socket. Use that one, stop it, or give the new server [its own socket](../reference/commands/afakt/afakt.toml.5.md#the-server-table) |
| An error with the path of a socket file, which says that nothing answers there | [A killed server leaves its socket file behind](../../knowledge/engineering/faults/socket-left-behind.md) |
| `file is not a database` | [Something damages the server's database file](../../knowledge/engineering/faults/database-file-damaged.md) |
| The database is newer than this afakt | [The server is older than its database](../../knowledge/engineering/faults/server-older-than-database.md) |

## A command can't use the server

| What you see | Go to |
| --- | --- |
| `server-unreachable` or `server-stopped` | If nobody started the server, or someone stopped it, run [`afakt server start`](../reference/commands/afakt/afakt-server-start.1.md). Otherwise, [it crashed](../../knowledge/engineering/faults/server-crash.md) |
| `the server may have saved the token` | [Something ends the creation of a secret partway](../../knowledge/engineering/faults/secret-create-interrupted.md) |
| `version-mismatch` | [The server and afakt have different versions](../../knowledge/engineering/faults/server-older-than-afakt.md) |
| `tool-missing` or `tool-untested` | [A vendor's tool is missing, too old, or too new](../../knowledge/engineering/faults/vendor-tool-unusable.md) |
| `secret-store-locked` | [The Mac locks its keychain](../../knowledge/engineering/faults/keychain-locked.md) |
| `secret-store-unanswered` | [The keychain asks again](../../knowledge/engineering/faults/keychain-asks-again.md) for permission |
| A window of macOS that asks about `afakt` and an item in the keychain | [The keychain asks again](../../knowledge/engineering/faults/keychain-asks-again.md) |

## A workload doesn't start

| What you see | Go to |
| --- | --- |
| `image-registry-unreachable` | [The image registry doesn't answer](../../knowledge/engineering/faults/image-registry-unreachable.md) |
| `image-download-slow` | [The image download is too slow](../../knowledge/engineering/faults/image-download-slow.md) |
| `image-token-refused` | [GitHub refuses the token for the private image](../../knowledge/engineering/faults/image-token-refused.md) |
| `image-not-signed` | [The private image has no valid signature](../../knowledge/engineering/faults/image-not-signed.md) |
| `image-cache-differs` | [The server uses another cache](../../knowledge/engineering/faults/server-uses-another-cache.md) |
| `mac-disk-full` | [The Mac's disk fills up](../../knowledge/engineering/faults/mac-disk-full.md) |
| `mount the image disk` | [Something damages an image's disk](../../knowledge/engineering/faults/image-disk-damaged.md) |
| `the workload ended`, with a reason and a log's path | [A workload fails to start](../../knowledge/engineering/faults/guest-boot-fails.md) |

## A command in a workload fails

| What you see | Go to |
| --- | --- |
| Status 137 | [A workload runs out of memory](../../knowledge/engineering/faults/workload-memory-full.md), or [its main process ended](../../knowledge/engineering/faults/main-process-ends-first.md) |
| Nothing for 60 seconds, and then that the workload doesn't answer | [Its guest](../../knowledge/engineering/faults/guest-stops-answering.md) or [its supervisor](../../knowledge/engineering/faults/supervisor-hangs.md) stops answering |
| `the connection to the guest was lost` | [The workload ended](../../knowledge/engineering/faults/workload-ends-during-command.md). If it still runs after a `run`, [the output stream broke](../../knowledge/engineering/faults/main-output-stream-breaks.md) |
| A command still runs after its terminal closed | [A running command loses its connection](../../knowledge/engineering/faults/client-disconnects.md) |
| `I/O error` or `no space left on device` | [The system disk](../../knowledge/engineering/faults/system-disk-full.md) or [the workspace](../../knowledge/engineering/faults/workspace-full.md) is full |
| `connection reset by peer` from a program that uses the network | [A workload can't reach a server](../../knowledge/engineering/faults/destination-unreachable.md) |
| `certificate is not yet valid` or `certificate has expired` from a program that uses the network | [A guest's clock is wrong](../../knowledge/engineering/faults/guest-clock-wrong.md) |
| The workload is `lost` | [Its supervisor crashed](../../knowledge/engineering/faults/supervisor-crash.md), or [the Mac restarted](../../knowledge/engineering/faults/mac-restarts.md) |

## An agent can't use its model

| What you see | Go to |
| --- | --- |
| `sign-in-not-renewed` | [The server can't renew an agy sign-in](../../knowledge/engineering/faults/sign-in-not-renewed.md) |
| `Failed to authenticate. API Error: 401` | [The model provider refuses a secret](../../knowledge/engineering/faults/provider-refuses-secret.md) |
| `You've hit your 5-hour limit` | [An account reaches its usage limit](../../knowledge/engineering/faults/usage-limit-reached.md) |
| `upstream-unreachable` | [The model provider doesn't answer](../../knowledge/engineering/faults/provider-unreachable.md) |
| `server-unavailable` | [The server is away](../../knowledge/engineering/faults/server-away-during-request.md). If it runs, [its socket for model requests is missing](../../knowledge/engineering/faults/model-socket-missing.md) |
| `server-hung` | [The server stopped answering](../../knowledge/engineering/faults/server-hangs.md). Check for a stopped process or restart the server |

## Cleaning up fails

| What you see | Go to |
| --- | --- |
| `delete` can't remove a folder, or `list` warns about one after a `delete` | [afakt can't delete a workload's files](../../knowledge/engineering/faults/files-undeletable.md) |
| After an interrupted `create` or `run`, `list` warns about a folder or shows a workload that you don't know | [Something ends a create partway](../../knowledge/engineering/faults/create-interrupted.md) |
| No cursor, or keys that work differently | [A killed program leaves the terminal changed](../../knowledge/engineering/faults/terminal-left-changed.md) |

If nothing here fits, search the [list of all faults](/knowledge/engineering/faults/).
