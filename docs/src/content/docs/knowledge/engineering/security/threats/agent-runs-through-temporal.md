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

Temporal has no sign-in. Another account on the computer can connect to it and read the prompts and results of the runs in its history. It can also take a run from a worker's queue and report a made-up result. If a worker with a name runs, the account can even start an agent on it with the user's LLM profile.

On a computer that an SSH forward to Temporal leads through, any account can do the same. If the user chose a Temporal service at another address, its operator can too.

## Controls

None for the connection ([TB12](../boundaries/server-and-workers-to-temporal.md)).

A run that somebody else starts gets a virtual machine like any other. It can't choose another harness, and the credential [stays in the server](../controls/credential-in-the-server.md).

## Residual

The user pays for the model requests of such a run. A faked result looks like a real one, because the server checks little. The launch ID has to be right, and a success needs the exit code 0 and no reason for a failure. Any other outcome can have any exit code.

Without a named worker, no agent starts, but other accounts can still read the history. Use agent runs only on a computer where you trust every account.
