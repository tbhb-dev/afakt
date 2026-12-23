---
type: Index
title: Faults
description: The failure conditions that afakt can meet, and what it does about each one today.
sidebar:
  label: Overview
  order: 0
tags: [faults]
status: draft
updated: "2026-12-22"
---

# Faults

A fault is a known failure condition, such as a full disk or a database that's down. It isn't necessarily a defect, and afakt may not handle it yet. Each fault has a page that says what harm it does, what afakt does about it today, and what to do when it happens.

The response is [what afakt does today](../../processes/fault-management/fault-pages.md#responses). The scores on each page run from 1 to 5, where 5 is the worst, and [they decide the priority](../../processes/fault-management/fault-pages.md#scores). Each list groups the faults by the worst outcome that they lead to.

These pages describe afakt at commit `14efda81`. They cover the server and the workloads on a Mac, including those that a worker creates. Nobody has analyzed agent launches yet. For attacks, see the [threat model](../security/threat-model/index.md).

Nobody has used most of afakt for real work yet, which makes most of the occurrence scores a guess.

## Someone loses work

| Fault | Area | Response | Priority | Tested |
| --- | --- | --- | --- | --- |
| [The Mac's disk fills up](mac-disk-full.md) | Workloads | None | High | No |
| [The server gets another program's database](wrong-database.md) | Server | None | High | Real service |
| [A workload's guest stops answering](guest-stops-answering.md) | Workloads | Stop | High | No |
| [A workload's supervisor crashes](supervisor-crash.md) | Workloads | Fail | High | Stand in |
| [The Mac restarts while workloads are running](mac-restarts.md) | Workloads | Fail | High | Stand in |

## The server or a worker is down

| Fault | Area | Response | Priority | Tested |
| --- | --- | --- | --- | --- |
| [Something interrupts a database update](migration-interrupted.md) | Server | Fail | High | Real service, Stand in |
| [Temporal turns the server's workers away](temporal-rejects-workers.md) | Server | None | Medium | No |
| [The database accepts a connection but doesn't answer](database-silent.md) | Server | None | Medium | No |
| [The server process crashes](server-crash.md) | Server | Panic | Medium | No |
| [PostgreSQL goes away while the server runs](postgresql-down.md) | Server | Recover | Medium | No |
| [The database password changes while the server runs](database-password-changes.md) | Server | None | Medium | No |
| [The server loses its connection to NATS](nats-down.md) | Server | Retry | Medium | No |
| [A killed server leaves its socket file behind](socket-left-behind.md) | Server | Fail | Medium | No |
| [A service that the server needs is down when it starts](service-down-at-start.md) | Server | Fail | Medium | No |
| [The built-in Temporal can't start](built-in-temporal-cannot-start.md) | Server | Panic | Medium | No |
| [The server is older than its database](server-older-than-database.md) | Server | Fail | Medium | No |
| [Something damages the server's database file](database-file-damaged.md) | Server | Fail | Low | No |

## A workload doesn't start

| Fault | Area | Response | Priority | Tested |
| --- | --- | --- | --- | --- |
| [A program that create needs is missing](image-program-missing.md) | Workloads | Fail | Medium | No |
| [A workload fails to start](guest-boot-fails.md) | Workloads | Fail | Medium | Stand in |
| [The image download is too slow](image-download-slow.md) | Workloads | Fail | Medium | Stand in |
| [The image registry doesn't answer](image-registry-unreachable.md) | Workloads | Fail | Medium | No |
| [Something damages the saved image](cached-image-damaged.md) | Workloads | Fail | Low | Stand in |
| [Something damages the blank workspace disk](workspace-template-damaged.md) | Workloads | Fail | Low | Stand in |

## Work can't continue

| Fault | Area | Response | Priority | Tested |
| --- | --- | --- | --- | --- |
| [A workload's system disk fills up](system-disk-full.md) | Workloads | None | High | No |
| [A workload's container service stops](container-service-stops.md) | Workloads | Fail | High | No |
| [A workload's supervisor stops answering](supervisor-hangs.md) | Workloads | None | Medium | Stand in |
| [A workload's workspace fills up](workspace-full.md) | Workloads | None | Medium | No |
| [The Mac runs short of memory](mac-memory-short.md) | Workloads | None | Medium | No |
| [A running workload is older than afakt](workload-older-than-afakt.md) | Workloads | Fail | Low | No |

## afakt gives a wrong answer

| Fault | Area | Response | Priority | Tested |
| --- | --- | --- | --- | --- |
| [The Mac sleeps while workloads are running](mac-sleeps.md) | Workloads | None | High | No |
| [A built-in service stops working](built-in-service-fails.md) | Server | None | Medium | No |
| [A workload ends while a command is using it](workload-ends-during-command.md) | Workloads | Fail | Medium | No |

## Something remains that should end

| Fault | Area | Response | Priority | Tested |
| --- | --- | --- | --- | --- |
| [A running command loses its connection](client-disconnects.md) | Workloads | None | High | No |
| [Someone leaves a workload running](workload-left-running.md) | Workloads | None | Low | No |
| [Something ends a create partway](create-interrupted.md) | Workloads | None | Low | No |
| [afakt can't delete a workload's files](files-undeletable.md) | Workloads | None | Low | No |

## Not in use yet

The code for these is in place, but no afakt command starts it yet.

| Fault | Area | Response | Priority | Tested |
| --- | --- | --- | --- | --- |
| [The server restarts during a create](restart-during-create.md) | Workers | None | High | No |
| [A worker's workload ends by itself](worker-workload-ends.md) | Workloads | None | High | No |
| [The database fails during a create](database-fails-during-create.md) | Workloads | Retry | Medium | No |
