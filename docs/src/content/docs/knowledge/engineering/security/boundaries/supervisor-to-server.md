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

In the new programs (`afakt-server-next`, `afakt-worker-next`, `afakt-workload-next`, and `afakt-workload-proxy-next`), there's no Unix socket `link.sock`. Supervisors, proxies, and workers talk to the server over HTTP/2 with Transport Layer Security (TLS) 1.3 on two dedicated listeners. Today's `afakt-server` and `afakt-worker` still use `link.sock` until the switch.

## Attack surface

### New programs (HTTP/2 over TLS)

The **workload API** serves a workload's supervisor and proxy, each with a signed token scoped to one workload, instance, and audience:

| Entry point | Caller | Data |
| --- | --- | --- |
| `POST /v1/token` | Supervisor | Token renewal, `llm` tokens for the proxy, and workload certificates |
| `GET /v1/workload-instances/{id}/credentials` | Supervisor | The values of credentials for the claimed instance |
| `POST /v1/workload-instances/{id}/workspace` | Supervisor | The starting commit and branch of the instance's workspace |
| `POST /v1/llm/requests` | Workload proxy | The workload's model requests and answers, using the `llm` token. The requests come from the guest, so they're untrusted |

The **worker API** serves joined workers, which show their SPIFFE certificate on each request (or a one-time worker token at join, and a signed statement from the lasting key at renewal):

| Entry point | Data |
| --- | --- |
| `POST /v1/join`, `POST /v1/token`, `GET /v1/whoami` | Worker enrollment, certificate renewal, and identity check |
| `POST /v1/worker-reports` | Worker version, labels, capacity, and running instances. Answers include reservations and stops |
| `GET /v1/workload-instances/{id}/preparation` | What the worker needs to prepare a reserved or claimed instance |
| `GET /v1/workload-instances/{id}/input` | The files that go into the workload |
| `POST /v1/workload-instances/{id}/claim` | The worker's claim of a reserved instance |
| `POST /v1/workload-instances/{id}/refusal` | The worker's word that it doesn't take a reserved instance |
| `POST /v1/workload-instances/{id}/image` | The worker's CPU type. The server pulls the [private image](server-to-registry.md) for that instance, and answers with pull progress, digests, and file sizes |
| `GET /v1/workload-instances/{id}/image/files/{digest}` | One file of that image. The server sends only a file that the image of that instance names, from an image that it pulled and checked. An answer never has the packages token or a link to the registry |
| `POST /v1/workload-instances/{id}/reissue` | A fresh workload API token for the instance's supervisor |
| `POST /v1/workload-instances/{id}/output` | Standard output and error of the main process in parts. They come from the guest, and they're untrusted |
| `PUT /v1/workload-instances/{id}/patch` | The patch of the workspace, at most 8 MiB, which the server stores. It comes from the guest, so it's untrusted. No worker sends it yet |
| `POST /v1/workload-instances/{id}/outcome` | The exit status |
| `POST /v1/workload-instances/{id}/end` | The end of the instance, after the virtual machine has stopped |

### Today's `afakt-server` and `afakt-worker`

Until the switch, today's `afakt-server` still listens on `link.sock` in [Z3](../zones/user-account.md) for model requests (with `Afakt-Workload-Id` and `Afakt-Profile` headers), repository copies, worker reports, and `/v1/starts/{id}/` instance routes.

## What protects it

In the new programs, every connection uses HTTP/2 over TLS 1.3 with no session tickets, and the client accepts only the server's SPIFFE identity:

- **Workload API:** each request sends a bearer token signed by the server's token key. The server checks the signature, audience, subject, and its own record of the instance on every request. It takes the workload ID and LLM profile from the token and instance record, never from request headers. Ending the instance or removing its worker revokes access on open connections too.
- **Worker API:** each request presents a worker certificate issued by the server's authority and listed in the server's database. The server checks the certificate, its expiry, and the worker's record on every request, and limits every `/v1/workload-instances/{id}/` route to the worker assigned that instance.

In today's `afakt-server`, `link.sock` sits in a private folder, and each side checks that the other runs as the same user. The server believes the workload ID, LLM profile, and worker ID in those requests, because both sides run on computers that the user trusts ([A1](../assumptions/trusted-computers.md)). When a remote `afakt-worker` forwards `link.sock` over OpenSSH, the Unix peer checks end at SSH, and workers also connect [to Temporal](server-and-workers-to-temporal.md).
