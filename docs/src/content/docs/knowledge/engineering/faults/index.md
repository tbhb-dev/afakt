---
type: Index
title: Faults
description: The failure conditions that afakt can meet, and what it does about each one today.
sidebar:
  label: Overview
  order: 0
tags: [faults]
status: draft
updated: "2026-12-23"
---

# Faults

A fault is a known failure condition, such as a full disk or a database that's down. It isn't necessarily a defect, and afakt may not handle it yet. Each fault has a page that says what harm it does, what afakt does about it today, and what to do when it happens.

The response is [what afakt does today](../../processes/fault-management/fault-pages.md#responses). The criticality is [severity times probability](../../processes/fault-management/fault-pages.md#scores), from 1 to 16. Each list groups the faults by the worst outcome that they lead to, with the most critical first.

The original analysis at `4b23707b` covers the server and the workloads on a Mac, including those that a worker creates. A later analysis covers `workload run` at `dbb7db75`. Nobody has analyzed agent launches yet. For attacks, see the [threat model](../security/threat-model/index.md).

Nobody has used most of afakt for real work yet, which makes most of the probabilities a guess.

## Someone loses work

| Fault | Area | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [The Mac restarts while workloads are running](mac-restarts.md) | Workloads | Fail | 12, critical | Stand in |
| [A workload's guest stops answering](guest-stops-answering.md) | Workloads | Stop | 8, critical | No |
| [A workload's supervisor crashes](supervisor-crash.md) | Workloads | Fail | 8, critical | Stand in |
| [The Mac's disk fills up](mac-disk-full.md) | Workloads | None | 8, critical | No |
| [The run command loses its connection](run-client-disconnects.md) | Workloads | Stop | 8, critical | Stand in |
| [The server gets another program's database](wrong-database.md) | Server | None | 8, critical | Real service |

## The server or a worker is down

| Fault | Area | Response | Criticality | Tested |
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

| Fault | Area | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A workload fails to start](guest-boot-fails.md) | Workloads | Fail | 4 | Stand in |
| [The image download is too slow](image-download-slow.md) | Workloads | Recover | 4 | Stand in |
| [The image registry doesn't answer](image-registry-unreachable.md) | Workloads | Fail | 4 | Stand in |
| [A workload's folders are unavailable](workload-folder-unwritable.md) | Workloads | Fail | 4 | No |
| [Something damages the blank workspace disk](workspace-template-damaged.md) | Workloads | Fail | 2 | Stand in |
| [Something damages the saved image](cached-image-damaged.md) | Workloads | Recover | 1 | Stand in |

## Work can't continue

| Fault | Area | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A workload's system disk fills up](system-disk-full.md) | Workloads | None | 9, critical | No |
| [A running workload is older than afakt](workload-older-than-afakt.md) | Workloads | Fail | 6, critical | No |
| [A workload's container service stops](container-service-stops.md) | Workloads | Fail | 6, critical | No |
| [A workload's supervisor stops answering](supervisor-hangs.md) | Workloads | None | 4 | Stand in |
| [A workload runs out of guest calls](guest-calls-full.md) | Workloads | Fail | 4 | No |
| [A workload's workspace fills up](workspace-full.md) | Workloads | None | 4 | No |
| [The reader of a main process's output stalls](run-output-blocked.md) | Workloads | None | 4 | No |
| [A main process's output stream ends early](main-output-stream-breaks.md) | Workloads | Retry | 2 | Stand in |

## afakt gives a wrong answer

| Fault | Area | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A built-in service stops working](built-in-service-fails.md) | Server | None | 4 | No |
| [A workload ends while a command is using it](workload-ends-during-command.md) | Workloads | Fail | 4 | No |
| [The supervisor can't save the exit status](exit-record-unwritable.md) | Workloads | None | 4 | No |
| [The Mac sleeps while workloads are running](mac-sleeps.md) | Workloads | None | 4 | No |

## Something remains that should end

| Fault | Area | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [Someone leaves a workload running](workload-left-running.md) | Workloads | None | 2 | No |
| [Something ends a create partway](create-interrupted.md) | Workloads | None | 2 | No |
| [afakt can't delete a workload's files](files-undeletable.md) | Workloads | None | 1 | No |

## Something can't be stopped

| Fault | Area | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A running command loses its connection](client-disconnects.md) | Workloads | None | 8, critical | No |

## The rest of the computer suffers

| Fault | Area | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [The Mac runs short of memory](mac-memory-short.md) | Workloads | None | 4 | No |

## Not in use yet

The code for these is in place, but no afakt command starts it yet.

| Fault | Area | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A worker's workload ends by itself](worker-workload-ends.md) | Workloads | None | 6, critical | No |
| [The server restarts during a create](restart-during-create.md) | Workers | None | 6, critical | No |
| [The database fails during a create](database-fails-during-create.md) | Workloads | Retry | 4 | No |

## Retired

These can't happen anymore.

| Fault | Area | Response | Criticality | Tested |
| --- | --- | --- | --- | --- |
| [A program that create needs is missing](image-program-missing.md) | Workloads | Fail | 8, critical | No |
