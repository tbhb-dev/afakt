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

When a remote worker forwards `link.sock` over OpenSSH, the Unix peer checks terminate at the SSH processes on each computer, and SSH authenticates the remote worker account. That account can use every LLM profile on the server. Prompts and answers stay in the workflow history of Temporal in readable form (24 hours or until restart for the built-in Temporal, or the namespace's retention period for an external one), so never put a secret into a prompt. Anyone who can write to a worker's queue starts an agent on that host with the server's LLM profiles. The built-in Temporal listens only on loopback (`127.0.0.1`) with no sign-in (`tbhb-dev/afakt#1391`), and the OpenSSH forward exposes it on the worker's loopback address, so any account on either computer can start runs and read prompts and answers. Use only computers where you trust every account.
