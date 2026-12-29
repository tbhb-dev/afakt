---
type: Trust Boundary
title: "Supervisor to the server (TB6)"
sidebar:
  order: 6
description: "The model requests of a workload, with its ID and its LLM profile."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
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

The model requests of a workload, and the answers. The supervisor adds the workload's ID and the LLM profile. The requests come from the guest, so they're as untrusted as the guest is.

## What protects it

Nothing that this model counts, because both sides run on computers that the user trusts ([A1](../assumptions/trusted-computers.md)). As a precaution, the socket is in a private folder, and each side checks that the other one has the same user.

When a remote worker forwards `link.sock` over OpenSSH, the Unix peer checks terminate at the SSH processes on each computer, and SSH authenticates the remote worker account. That account can use every LLM profile on the server. Workers also connect [to Temporal](server-and-workers-to-temporal.md).
