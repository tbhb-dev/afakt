---
type: Trust Boundary
title: "Supervisor to the server (TB6)"
sidebar:
  order: 6
description: "The model requests of a workload, with its ID and its LLM profile."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01manwjcmge50s13y2zm8vt599
x-afakt-label: TB6
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/user-account.md
  protected-by:
    - ../controls/private-model-socket.md
---

# Supervisor to the server (TB6)

Both sides are in [Z3](../zones/user-account.md).

## What crosses

The model requests of a workload, and the answers. The supervisor adds the workload's ID and the LLM profile. The requests come from the guest, so they're as untrusted as the guest is.

## What protects it

A private socket, where each side checks the user of the other one ([C13](../controls/private-model-socket.md)).
