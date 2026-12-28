---
type: Threat
title: "Model credential misused (R9)"
sidebar:
  order: 9
description: "Someone uses up what the user pays the model provider for, or gets the credential itself."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01manwjckvfd59fcanr9hkajkd
x-afakt-label: R9
x-afakt-threat-severity: medium
x-afakt-threat-likelihood: likely
x-afakt-threat-risk: high
x-afakt-layers: [L1, L4]
x-afakt-asi: [T4, T39]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
    - ../actors/runaway-program.md
    - ../actors/another-account.md
---

# Model credential misused (R9)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Medium | `Likely` | High | L1, L4 | T4, T39 | [TA1](../actors/hostile-guest-code.md), [TA3](../actors/runaway-program.md), [TA4](../actors/another-account.md) |

## Attack

This needs an LLM profile. The server can save its credential only on a Mac. A program in a workload sends model requests without end, or uses the user's account at the provider for something else. For Codex, that can be the settings and plugins of the ChatGPT account. With `agy`, it can read the details of the Google Account, such as the email address. Even without an attacker, an agent in a loop does the same.

Hostile code or another account on the computer can also try to get the credential, to use it from anywhere.

## Controls

- afakt never gives the credential to a workload ([C12](../controls/credential-in-the-server.md)).
- Another account on the computer can't connect to the server's socket for model requests ([C13](../controls/private-model-socket.md)).
- To end all use at once, [stop the server](../../../../manual/guides/workloads/stop-model-use.md).

## Residual

afakt doesn't limit the number of requests or what they cost. Only the provider's own limits do. Each request also adds a line to the server's log, which has no limit on its size if you save it to a file. The likelihood is high for that reason, because an agent in a loop is enough.

Workers with a name open another way. Any account on its computer, or on a computer that its connection to Temporal leads through, can start an agent with the user's LLM profile. The agent runs in a virtual machine and doesn't see the credential ([R14](agent-runs-through-temporal.md)). Any program of the user's own account can start agents through the server, and no person has to agree.

The server has the credential in its memory and runs without a sandbox. Whoever takes over the server gets the credential too ([R1](host-process-takeover.md)). One way there is a bug in the code that reads the registry's answers, when the server downloads the private image ([TB9](../boundaries/server-to-registry.md)).
