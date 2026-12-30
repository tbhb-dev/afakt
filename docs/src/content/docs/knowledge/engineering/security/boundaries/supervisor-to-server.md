---
type: Trust Boundary
title: "Supervisor to the server (TB6)"
sidebar:
  order: 6
description: "What supervisors and workers exchange with the server: model requests, repositories, worker reports, and the inputs and results of workload starts."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
x-afakt-id: 01manwjcmge50s13y2zm8vt599
x-afakt-label: TB6
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/user-account.md
  protected-by: []
---

# Supervisor to the server (TB6)

Both sides are in [Z3](../zones/user-account.md).

## What crosses

These go over the server's Unix socket `link.sock`:

- **From a supervisor:** the model requests of its workload, and the answers. The supervisor adds the workload's ID and the LLM profile. The requests come from the guest, so they're as untrusted as the guest is.
- **To a worker:** the [copy of a repository](../assets/repository-copy.md) for an agent run. The worker sends the launch's ID, and the server gives each copy out once.
- **To the server:** reports about a worker, with its ID, name, version, and free room. While it runs, a named `afakt-worker` sends such reports again and again.
- **From a worker, about a workload start that it has claimed:** the standard output and error of the main process in parts (`output`), and the exit status (`outcome`). After the virtual machine has stopped, the worker also reports the end of the start (`end`). The output comes from the guest, and it's untrusted.

The last three are routes below `/v1/starts/{id}/`, and so are the ones in this table. They're all on `main`. But no worker claims a start yet, so nobody uses these routes today:

| Route | Contents | Who may call it |
| --- | --- | --- |
| `GET preparation` | The server's answer with what the worker needs to prepare the start | The worker with a reserved or claimed start |
| `GET input` | The files that go into the workload | The worker that has claimed the start |
| `POST claim` | The worker's claim of a reserved start | The worker with the reservation for the start |
| `POST refusal` | The worker's word that it doesn't take a reserved start | The same worker |

## What protects it

Nothing that this model counts, because both sides run on computers that the user trusts ([A1](../assumptions/trusted-computers.md)). As a precaution, the socket is in a private folder, and each side checks that the other one has the same user.

The server doesn't check whose ID a request has. Each program of that user can use any LLM profile, and send a report with any worker's ID. With a launch's ID, it can also take the repository before the launch's worker does. For a route about a start, the caller names a worker, its run, and the reservation number. The server checks that these belong to the start. It can't check that the caller is that worker. A program of the same user that knows these values can send false output or a false end. It can also read the input.

When a remote worker forwards `link.sock` over OpenSSH, the Unix peer checks terminate at the SSH processes on each computer, and SSH authenticates the remote worker account. That account can do on this socket whatever the server's own user can. Workers also connect [to Temporal](server-and-workers-to-temporal.md).
