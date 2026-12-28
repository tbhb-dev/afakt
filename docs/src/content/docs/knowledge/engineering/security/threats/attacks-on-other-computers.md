---
type: Threat
title: "Attacks on other computers by a guest (R10)"
sidebar:
  order: 10
description: "A program in a workload attacks other computers, from the user's own internet address."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01maq9krabe9zaf93nwxstmzg8
x-afakt-label: R10
x-afakt-threat-severity: medium
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: medium
x-afakt-layers: [L4]
x-afakt-asi: [T2, T3]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
    - ../actors/image-publisher.md
    - ../actors/runaway-program.md
---

# Attacks on other computers by a guest (R10)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Medium | `Possible` | Medium | L4 | T2, T3 | [TA1](../actors/hostile-guest-code.md), [TA2](../actors/image-publisher.md), [TA3](../actors/runaway-program.md) |

## Attack

A program in the workload connects to other computers:

- **In the user's own network.** It looks for routers, printers, and services that trust everybody in that network.
- **On the internet.** It scans for open services or sends spam. It can also overload a server, and a program in a loop does that without an attacker.

The connections come from the computer's own address. To the other side, the user did this. A service that lets the user in because of that address lets the program in too.

## Controls

The supervisor connects a guest only to public addresses, and to the private ones that the user allowed ([C14](../controls/public-addresses-only.md)).

## Residual

Every public address is within reach, on each TCP port. afakt limits the number of open connections ([C4](../controls/one-kind-of-guest-request.md)). A guest can still open hundreds of new ones for each second, and afakt doesn't limit how much they transfer. If somebody complains about the traffic, the user's internet provider can close the connection.

Parts of the user's own site can have public addresses too. [C14](../controls/public-addresses-only.md) lists those that afakt doesn't refuse.
