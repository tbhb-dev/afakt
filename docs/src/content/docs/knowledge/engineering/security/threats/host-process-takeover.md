---
type: Threat
title: "Host process taken over by a guest (R1)"
sidebar:
  order: 1
description: "A guest takes over a process on the Mac that reads its data, and gets the user's rights."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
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

Code in the guest becomes root and replaces the guest's side of the connection. It then sends crafted bytes to find a bug in a process on the Mac.

The supervisor reads these:

- the stream protocol
- the answers during the boot
- the requests for image parts
- the output and exit status of the workload's main process, until that process ends

`afakt` reads the output frames of each command that `exec` or `shell` runs.

## Controls

- The guest gets one connection for each boot ([C5](../controls/one-connection-per-boot.md)).
- Each frame has a size limit, checked before the host allocates memory for it, and the number of open requests has a limit too ([C6](../controls/guest-message-limits.md)).
- The supervisor answers one kind of request, for image parts that it looks up by digest ([C4](../controls/one-kind-of-guest-request.md)).
- The supervisor's environment contains none of the user's tokens ([C8](../controls/minimal-supervisor-environment.md)).

## Residual

Neither process has a sandbox. One exploitable bug gives an attacker the user's account, including the files, the credentials, and each other workload. The likelihood is low because the code that reads guest bytes is small and written in Go, which rules out most memory errors. Fuzz tests exercise some of that code with made-up bytes. No hostile guest exercises it.
