---
type: Threat
title: "Data sent to the model provider by a guest (R8)"
sidebar:
  order: 8
description: "A program in a workload with an LLM profile sends out what it can read, inside model requests."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01manwjcksesqsz1kcea711321
x-afakt-label: R8
x-afakt-threat-severity: high
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: high
x-afakt-layers: [L1, L4, L6]
x-afakt-asi: [T2, T24]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
---

# Data sent to the model provider by a guest (R8)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| High | `Possible` | High | L1, L4, L6 | T2, T24 | [TA1](../actors/hostile-guest-code.md) |

## Attack

This needs a workload with an LLM profile. Hostile code reads the files in the workload, such as a copied repository, and what the user types into it. It then puts that into a request to the model provider:

- With a credential of its own, the request goes to somebody else's account at the same provider.
- With the user's credential, the request can make the provider's servers open an address that the attacker chose, if the provider offers that. The server passes on such a request unchanged.

An agent sends what it reads to the provider in any case, because that's how it works.

## Controls

The guest can reach only the model provider ([C4](../controls/one-kind-of-guest-request.md)). A copied repository has the files of one commit and no history ([C15](../controls/only-the-checked-out-commit.md)).

## Residual

afakt doesn't check what a request contains, or whose credential it has. Treat everything in a workload with an LLM profile as something that can get out. The server's log has the time, the workload, the path, and the size of each request, but not its text. The guest chooses the path.
