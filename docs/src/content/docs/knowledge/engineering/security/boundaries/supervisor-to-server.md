---
type: Trust Boundary
title: "Supervisor to the server (TB6)"
sidebar:
  order: 6
description: "What supervisors and workers exchange with the server: model requests, repositories, worker reports, and the inputs and results of workload instances."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-31"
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

## Attack surface

### New programs

On its [workload API](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#workload-api) alone, `afakt-server-next` takes `POST /v1/llm/requests` over HTTP/2 with Transport Layer Security (TLS). For each request, the server checks the proxy's model token and the instance. A model token identifies its workload. The instance record supplies the LLM profile. Guest requests remain untrusted.

With its own token, the supervisor uses the same API to get credentials and to record what the workspace started with. Each `afakt-worker-next` process connects over TLS and shows its certificate on the worker API, including for the instance routes below `/v1/workload-instances/{id}/`.

### Programs in use today

`afakt-server` serves these entry points on its Unix socket `link.sock`:

| Entry point | Data |
| --- | --- |
| Model requests, from a supervisor | The requests of its workload, and the answers. The supervisor adds the workload's ID and the LLM profile. The requests come from the guest, so they're as untrusted as the guest is |
| Repositories, for a worker | The [copy of a repository](../assets/repository-copy.md) for an agent run. The worker sends the launch's ID, and the server gives each copy out once |
| Reports about a worker | Its ID, name, version, and free room. While it runs, a named `afakt-worker` sends such reports again and again |
| `GET preparation`, for the worker with a reserved or claimed instance | The server's answer with what the worker needs to prepare the instance |
| `GET input`, for the worker that has claimed the instance | The files that go into the workload |
| `POST claim`, from the worker with the reservation for the instance | The worker's claim of a reserved instance |
| `POST refusal`, from the same worker | The worker's word that it doesn't take a reserved instance |
| `POST image`, from the worker with a reserved or claimed instance | The worker's CPU type. The server pulls the [private image](server-to-registry.md) for that instance, and answers with the pull's progress and, at its end, the digests and sizes of the image's files |
| `GET image/files/{digest}`, from the same worker | One file of that image. The server sends only a file that the image of that instance names, from an image that it pulled and checked. An answer never has the packages token or a link to the registry |
| `output`, from the worker that has claimed the instance | The standard output and error of the main process in parts. They come from the guest, and they're untrusted |
| `outcome`, from the same worker | The exit status |
| `end`, from the same worker | The end of the instance, after the virtual machine has stopped |

The instance routes on this socket are below `/v1/starts/{id}/`. In the new programs, both image routes are on the worker API.

## What protects it

TLS 1.3 protects both the worker API and the workload API. Callers check the server's SPIFFE identity. The server checks the worker's certificate or the workload's token and the corresponding record on each request. See [the proof for each route](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#the-proof-for-each-route) for the join and renewal rules.

For the Unix socket of `afakt-server`, there is no protection that this model counts, because both sides run on computers that the user trusts ([A1](../assumptions/trusted-computers.md)). As a precaution, the socket is in a private folder, and each side checks that the other one has the same user.

The server doesn't check whose ID a request has. Each program of that user can use any LLM profile, and send a report with any worker's ID. With a launch's ID, it can also take the repository before the launch's worker does. For a route about an instance on `link.sock`, the caller names a worker, its run, and the reservation number. The server checks that these belong to the instance. It can't check that the caller is that worker. A program of the same user that knows these values can send false output or a false end. It can also read the input. The image routes are only on the worker API of `afakt-server-next`, where the worker shows its certificate, so another program of the same user can't pull or read the files of the private image with known values.

When a remote worker forwards `link.sock` over OpenSSH, the Unix peer checks terminate at the SSH processes on each computer, and SSH authenticates the remote worker account. That account can do on this socket whatever the server's own user can. Workers also connect [to Temporal](server-and-workers-to-temporal.md).
