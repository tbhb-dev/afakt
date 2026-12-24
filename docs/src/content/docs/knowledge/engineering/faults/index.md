---
type: Index
title: Faults
description: The failure conditions that afakt can meet, and what it does about each one today.
sidebar:
  label: Overview
  order: 0
tags: [faults]
status: draft
updated: "2026-12-24"
---

# Faults

A fault is a known failure condition, such as a full disk or a database that's down. It isn't necessarily a defect, and afakt may not handle it yet. Each fault has a page that says what harm it does, what afakt does about it today, and what to do when it happens.

The response is [what afakt does today](../../processes/fault-management/fault-pages.md#responses). The criticality is [severity times probability](../../processes/fault-management/fault-pages.md#scores), from 1 to 16. Each list groups the faults by the worst outcome that they lead to, with the most critical first.

The original analysis at `4b23707b` covers the server and the workloads on a Mac, including those that a worker creates. A later analysis covers `workload run` at `dbb7db75`. Nobody has analyzed agent launches yet. For attacks, see the [threat model](../security/threat-model/index.md).

Nobody has used most of afakt for real work yet, which makes most of the probabilities a guess.

## Someone loses work

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [The run command loses its connection](run-client-disconnects.md) | Supervisor | Stop | 16, critical | Stand in |
| [The Mac restarts while workloads are running](mac-restarts.md) | Workload commands | Fail | 12, critical | Stand in |
| [A workload's guest stops answering](guest-stops-answering.md) | Workload commands | None | 8, critical | Stand in |
| [A workload's supervisor crashes](supervisor-crash.md) | Workload commands | Fail | 8, critical | Stand in |
| [The Mac's disk fills up](mac-disk-full.md) | afakt | None | 8, critical | No |
| [The server gets another program's database](wrong-database.md) | Server | None | 8, critical | Real service |

## The server or a worker is down

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [Something interrupts a database update](migration-interrupted.md) | Server | Fail | 6, critical | Real service, Stand in |
| [A killed server leaves its socket file behind](socket-left-behind.md) | Server | Fail | 4 | No |
| [A service that the server needs is down when it starts](service-down-at-start.md) | Server | Fail | 4 | No |
| [PostgreSQL goes away while the server runs](postgresql-down.md) | Server | Recover | 4 | No |
| [Temporal turns the server's workers away](temporal-rejects-workers.md) | Server | None | 4 | No |
| [The built-in Temporal can't start](built-in-temporal-cannot-start.md) | Server | Panic | 4 | No |
| [The database accepts a connection but doesn't answer](database-silent.md) | Server | Fail | 4 | No |
| [The database password changes while the server runs](database-password-changes.md) | Server | None | 4 | No |
| [The server is older than its database](server-older-than-database.md) | Server | Fail | 4 | No |
| [The server loses its connection to NATS](nats-down.md) | Server | Retry | 4 | No |
| [The server process crashes](server-crash.md) | Server | Panic | 4 | No |
| [Something damages the server's database file](database-file-damaged.md) | Server | Fail | 2 | No |

## A workload doesn't start

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A workload fails to start](guest-boot-fails.md) | afakt | Fail | 4 | Stand in |
| [The image download is too slow](image-download-slow.md) | Workload commands | Recover | 4 | Stand in |
| [The image registry doesn't answer](image-registry-unreachable.md) | Workload commands | Fail | 4 | Stand in |
| [A workload's folders are unavailable](workload-folder-unwritable.md) | Workload commands | Fail | 4 | No |
| [Something damages the blank workspace disk](workspace-template-damaged.md) | Workload commands | Fail | 2 | Stand in |
| [Something damages the saved image](cached-image-damaged.md) | Workload commands | Recover | 1 | Stand in |

## Work can't continue

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A workload's system disk fills up](system-disk-full.md) | Workload | None | 9, critical | No |
| [A running workload is older than afakt](workload-older-than-afakt.md) | Workload commands | Fail | 6, critical | No |
| [A workload's container service stops](container-service-stops.md) | Workload | Fail | 6, critical | No |
| [A workload's supervisor stops answering](supervisor-hangs.md) | Workload commands | None | 4 | Stand in |
| [A workload's workspace fills up](workspace-full.md) | Workload commands | None | 4 | No |
| [The reader of a main process's output stalls](run-output-blocked.md) | Run command | None | 4 | No |
| [A main process's output stream ends early](main-output-stream-breaks.md) | afakt | Retry | 2 | Stand in |

## afakt gives a wrong answer

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A built-in service stops working](built-in-service-fails.md) | Server | None | 4 | No |
| [A workload ends while a command is using it](workload-ends-during-command.md) | Workload commands | Fail | 4 | No |
| [The Mac sleeps while workloads are running](mac-sleeps.md) | Supervisor | None | 4 | No |

## Something remains that should end

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [Someone leaves a workload running](workload-left-running.md) | Workload commands | None | 4 | No |
| [Something ends a create partway](create-interrupted.md) | Workload commands | None | 2 | No |
| [afakt can't delete a workload's files](files-undeletable.md) | afakt | None | 1 | No |

## Something can't be stopped

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A running command loses its connection](client-disconnects.md) | Workload commands | None | 8, critical | No |

## The rest of the computer suffers

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [The Mac runs short of memory](mac-memory-short.md) | Workload commands | None | 4 | No |

## Not in use yet

The code for these is in place, but no afakt command starts it yet.

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A worker's workload ends by itself](worker-workload-ends.md) | Worker | None | 6, critical | No |
| [The server restarts during a create](restart-during-create.md) | Server | None | 6, critical | No |
| [The database fails during a create](database-fails-during-create.md) | Worker | Retry | 4 | No |

## Retired

These can't happen anymore.

| Fault | System | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A program that create needs is missing](image-program-missing.md) | Create command | Fail | 8, critical | No |
