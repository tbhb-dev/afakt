---
type: Threat
title: "Agent runs started, read, or faked through Temporal (R14)"
sidebar:
  order: 14
description: "Somebody who can connect to Temporal uses the agent runs of the user."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01maxjf8hkeaz941z8q34tt1hb
x-afakt-label: R14
x-afakt-threat-severity: medium
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: medium
x-afakt-layers: [L4]
x-afakt-asi: [T9, T12]
x-afakt-relations:
  carried-out-by:
    - ../actors/another-account.md
---

# Agent runs started, read, or faked through Temporal (R14)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Medium | `Possible` | Medium | L4 | T9, T12 | [TA4](../actors/another-account.md) |

## Attack

This needs a worker with a name. Temporal has no sign-in, so another account on the computer can connect to it. That's enough to start an agent with the user's LLM profile. The account can also read the prompts and results of earlier runs, or take a run from the worker's queue and report a result of its own.

On a computer that an SSH forward to Temporal leads through, any account can do the same. If the user chose a Temporal service at another address, its operator can too.

## Controls

None for the connection ([TB12](../boundaries/server-and-workers-to-temporal.md)).

A run that somebody else starts gets a virtual machine like any other. It can't choose another harness, and the credential [stays in the server](../controls/credential-in-the-server.md).

## Residual

The user pays for the model requests of such a run. A faked result looks like a real one, because the server only checks for the right launch ID and an outcome that fits the exit code.

Without a named worker, nobody takes the runs. Start one only on a computer where you trust every account.
