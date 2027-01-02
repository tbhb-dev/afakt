---
type: Threat
title: "Host process taken over by a guest (R1)"
sidebar:
  order: 1
description: "A guest takes over a process on the computer that reads its data, and gets the user's rights."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gsme3p8kjkbw5cr2s7d
x-afakt-label: R1
x-afakt-threat-severity: critical
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: high
x-afakt-layers: [L4]
x-afakt-asi: [T11, T3]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
    - ../actors/image-publisher.md
---

# Host process taken over by a guest (R1)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Critical | `Unlikely` | High | L4 | T11, T3 | [TA1](../actors/hostile-guest-code.md), [TA2](../actors/image-publisher.md) |

## Attack

Code in the guest becomes root and replaces the guest's side of the connection. It then sends crafted bytes to find a bug in a process on the computer.

The supervisor reads these:

- the sign-in, with Transport Layer Security (TLS) and HTTP/2
- the answers to its own calls, and the message that the container has ended
- the requests for a connection, each with a name that the computer then looks up
- the bytes of each connection that a guest opened to another computer, which it copies unread
- with an LLM profile, the model requests, which use TLS and HTTP
- the output and exit status of each command, which it checks and passes on
- later, a patch of the workspace, which it counts and hashes unread, and a status with the size and the digest

`afakt` reads that output again, and each error text from the guest. With an LLM profile, `afakt-server` reads the model requests.

## Controls

- The guest signs in once for each boot ([C5](../controls/one-connection-per-boot.md)).
- Each message has a size limit, checked before the host allocates memory for it, and the number of frames and streams has a limit too ([C6](../controls/guest-message-limits.md)).
- The supervisor refuses every request from the guest but one kind ([C4](../controls/one-kind-of-guest-request.md)).
- The supervisor's environment contains none of the user's tokens ([C8](../controls/minimal-supervisor-environment.md)).

## Residual

These processes run without a sandbox. `afakt-server` also has the model provider's credential in memory. One exploitable bug gives an attacker the user's account, including the files, the credentials, and each other workload. The likelihood is low because Go rules out most memory errors in the code that reads guest bytes. The code for TLS and HTTP/2 comes from Go's standard library. Fuzz tests exercise some of that code with made-up bytes. No hostile guest exercises it.
